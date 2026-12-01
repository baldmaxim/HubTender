package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/su10/hubtender/backend/internal/storage"
)

// Формирование, отправка, отмена пакетов и выдача файла (docs/TENDER_QA.md §3–§4).

const qaMaxPackageQuestions = 300

var qaStatusLabels = map[string]string{
	QAStatusDraft: "Черновик", QAStatusReview: "На проверке", QAStatusReady: "Готов к отправке",
	QAStatusSent: "Отправлен", QAStatusPartial: "Частичный ответ", QAStatusAnswered: "Ответ получен",
	QAStatusClosed: "Закрыт", QAStatusWithdrawn: "Снят",
}

var qaIDEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// qaRandomID — 8 символов base32 (A-Z, 2-7) из случайных байт.
func qaRandomID() (string, error) {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("tenderQA random id: %w", err)
	}
	return qaIDEncoding.EncodeToString(b), nil
}

// qaFreshIDs генерирует public_id пакета и n external_id строк, которых ещё нет в БД и друг среди друга.
func qaFreshIDs(ctx context.Context, q Querier, n int) (string, []string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		pub, err := qaRandomID()
		if err != nil {
			return "", nil, err
		}
		pub = "TH-P-" + pub
		seen := map[string]bool{}
		ext := make([]string, 0, n)
		for len(ext) < n {
			id, err := qaRandomID()
			if err != nil {
				return "", nil, err
			}
			id = "TH-" + id
			if !seen[id] {
				seen[id] = true
				ext = append(ext, id)
			}
		}
		var taken bool
		if err := q.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM public.tender_qa_packages WHERE public_id = $1)
			    OR EXISTS (SELECT 1 FROM public.tender_qa_package_items WHERE external_id = ANY($2::text[]))`,
			pub, ext).Scan(&taken); err != nil {
			return "", nil, fmt.Errorf("tenderQA fresh ids: %w", err)
		}
		if !taken {
			return pub, ext, nil
		}
	}
	return "", nil, errors.New("tenderQA: не удалось выдать уникальные ID пакета")
}

func qaJoinRef(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

type qaLockedQuestion struct {
	QAFormQuestion
	Direction string
	Status    string
}

// lockFormQuestions блокирует вопросы (по id — единый порядок) и возвращает их в порядке запроса.
func lockFormQuestions(ctx context.Context, tx pgx.Tx, tenderNumber string, ids []string) ([]qaLockedQuestion, error) {
	rows, err := tx.Query(ctx, `
		SELECT q.id::text, q.seq, q.direction, q.status, v.id::text, v.version_no, v.text,
		       COALESCE(v.section, ''), COALESCE(v.doc_cipher, ''), COALESCE(v.doc_sheet, ''),
		       COALESCE(v.basis, ''), COALESCE(v.external_note, '')
		FROM public.tender_qa_questions q
		JOIN public.tender_qa_question_versions v ON v.question_id = q.id AND v.version_no = q.current_version
		WHERE q.tender_number = $1 AND q.id = ANY($2::uuid[])
		ORDER BY q.id
		FOR UPDATE OF q`, tenderNumber, ids)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.lockFormQuestions: %w", err)
	}
	defer rows.Close()
	byID := map[string]qaLockedQuestion{}
	for rows.Next() {
		var lq qaLockedQuestion
		if err := rows.Scan(&lq.QuestionID, &lq.Seq, &lq.Direction, &lq.Status, &lq.VersionID, &lq.VersionNo, &lq.Text,
			&lq.Section, &lq.DocCipher, &lq.DocSheet, &lq.Basis, &lq.ExternalNote); err != nil {
			return nil, fmt.Errorf("tenderQA.lockFormQuestions scan: %w", err)
		}
		byID[lq.QuestionID] = lq
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]qaLockedQuestion, 0, len(ids))
	for _, id := range ids {
		lq, ok := byID[id]
		if !ok {
			return nil, NewQAError(QACodeValidation, "Вопрос не найден в этом тендере")
		}
		out = append(out, lq)
	}
	return out, nil
}

// qaCheckFormQuestions: сначала конфликт с живым пакетом (статус вопроса при формировании
// не меняется, поэтому параллельного соперника отсекает только эта проверка), затем состояние.
func qaCheckFormQuestions(ctx context.Context, tx pgx.Tx, qs []qaLockedQuestion) error {
	versionIDs := make([]string, len(qs))
	for i, q := range qs {
		versionIDs[i] = q.VersionID
	}
	rows, err := tx.Query(ctx, `
		SELECT i.question_version_id::text, p.number
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		WHERE i.active AND i.question_version_id = ANY($1::uuid[])`, versionIDs)
	if err != nil {
		return fmt.Errorf("tenderQA.checkFormQuestions: %w", err)
	}
	live := map[string]int{}
	for rows.Next() {
		var vid string
		var num int
		if err := rows.Scan(&vid, &num); err != nil {
			rows.Close()
			return fmt.Errorf("tenderQA.checkFormQuestions scan: %w", err)
		}
		live[vid] = num
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, q := range qs {
		if num, ok := live[q.VersionID]; ok {
			return NewQAError(QACodePackageConflict, fmt.Sprintf("Вопрос В-%d уже в пакете №%d", q.Seq, num))
		}
	}
	for _, q := range qs {
		if q.Direction != QADirectionOutgoing {
			return NewQAError(QACodeValidation, fmt.Sprintf("Вопрос В-%d — вопрос заказчика, в пакет он не попадает", q.Seq))
		}
		if !IsQAUnsentStatus(q.Status) {
			return NewQAError(QACodeValidation, fmt.Sprintf("Вопрос В-%d уже отправлен или закрыт (статус «%s»)", q.Seq, qaStatusLabels[q.Status]))
		}
	}
	return nil
}

// qaFormAttachments — вложения вопросов: картинки и прочие файлы. Форма пакета (include_attachments)
// берёт только внешние (onlyExternal), полная форма для заказчика — все вложения вопроса.
func qaFormAttachments(ctx context.Context, q Querier, files *storage.Storage, tenderNumber string, ids []string, onlyExternal bool) (map[string][]QAFormAttachment, error) {
	rows, err := q.Query(ctx, `
		SELECT owner_id::text, file_name, mime, content, storage_key
		FROM public.tender_qa_attachments
		WHERE tender_number = $1 AND owner_type = 'question' AND (is_external OR NOT $3) AND owner_id = ANY($2::uuid[])
		ORDER BY created_at, id`, tenderNumber, ids, onlyExternal)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.formAttachments: %w", err)
	}
	defer rows.Close()
	out := map[string][]QAFormAttachment{}
	for rows.Next() {
		var owner string
		var a QAFormAttachment
		var key *string
		if err := rows.Scan(&owner, &a.Name, &a.Mime, &a.Data, &key); err != nil {
			return nil, fmt.Errorf("tenderQA.formAttachments scan: %w", err)
		}
		if a.Data == nil && key != nil {
			data, err := files.ReadAll(ctx, *key)
			if err != nil {
				return nil, fmt.Errorf("tenderQA.formAttachments storage: %w", err)
			}
			a.Data = data
		}
		out[owner] = append(out[owner], a)
	}
	return out, rows.Err()
}

// FormPackage формирует пакет одной транзакцией: блокировка тендера, вопросы FOR UPDATE,
// проверки, номер и ID, сборка Excel через build, вставка пакета и строк.
func (r *TenderQARepo) FormPackage(ctx context.Context, tenderNumber, userID string, in QAPackageFormInput,
	build func(QAPackageFormData) (QAPackageFile, error)) (*QAPackage, error) {
	if len(in.QuestionIDs) == 0 {
		return nil, NewQAError(QACodeValidation, "Выберите хотя бы один вопрос")
	}
	if len(in.QuestionIDs) > qaMaxPackageQuestions {
		return nil, NewQAError(QACodeValidation, fmt.Sprintf("В пакете не больше %d вопросов", qaMaxPackageQuestions))
	}
	var pkg *QAPackage
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		qs, err := lockFormQuestions(ctx, tx, tenderNumber, in.QuestionIDs)
		if err != nil {
			return err
		}
		if err := qaCheckFormQuestions(ctx, tx, qs); err != nil {
			return err
		}
		var number int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(number), 0) + 1 FROM public.tender_qa_packages WHERE tender_number = $1`,
			tenderNumber).Scan(&number); err != nil {
			return fmt.Errorf("tenderQA.FormPackage number: %w", err)
		}
		publicID, extIDs, err := qaFreshIDs(ctx, tx, len(qs))
		if err != nil {
			return err
		}
		var atts map[string][]QAFormAttachment
		if in.IncludeAttachments {
			if atts, err = qaFormAttachments(ctx, tx, qaFilesFor(tx).files, tenderNumber, in.QuestionIDs, true); err != nil {
				return err
			}
		}
		req, err := loadRequisites(ctx, tx, tenderNumber)
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return fmt.Errorf("tenderQA.FormPackage now: %w", err)
		}
		data := QAPackageFormData{
			TenderNumber: tenderNumber, Number: number, PublicID: publicID, FormedAt: now,
			IncludeNotes: in.IncludeNotes, IncludeAttachments: in.IncludeAttachments, Requisites: req,
			Questions: make([]QAFormQuestion, len(qs)),
		}
		for i, q := range qs {
			fq := q.QAFormQuestion
			fq.FormNo, fq.ExternalID = i+1, extIDs[i]
			fq.Attachments = atts[q.QuestionID]
			data.Questions[i] = fq
		}
		file, err := build(data)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(file.Content)
		sha := hex.EncodeToString(sum[:])
		content, key, err := qaFilesFor(tx).store(ctx, storage.AreaQAPackages, tenderNumber, file.Name, qaXlsxMime, file.Content)
		if err != nil {
			return err
		}

		var pid string
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.tender_qa_packages
				(tender_number, number, public_id, status, template_version, include_notes, include_attachments,
				 file_content, storage_key, file_name, file_sha256, formed_at, formed_by)
			VALUES ($1, $2, $3, 'formed', 'base-v1', $4, $5, $6, $7, $8, $9, $10, NULLIF($11, '')::uuid)
			RETURNING id::text`,
			tenderNumber, number, publicID, in.IncludeNotes, in.IncludeAttachments,
			content, key, file.Name, sha, now, userID).Scan(&pid); err != nil {
			return qaPackageInsertErr(err)
		}
		for _, q := range data.Questions {
			note := ""
			if in.IncludeNotes {
				note = strings.TrimSpace(q.ExternalNote)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.tender_qa_package_items
					(package_id, question_id, question_version_id, form_no, external_id,
					 text_snapshot, ref_snapshot, basis_snapshot, note_snapshot)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''))`,
				pid, q.QuestionID, q.VersionID, q.FormNo, q.ExternalID, q.Text,
				qaJoinRef(q.Section, q.DocCipher, q.DocSheet), strings.TrimSpace(q.Basis), note); err != nil {
				return qaPackageInsertErr(err)
			}
		}
		if err := qaAudit(ctx, tx, tenderNumber, "package", pid, "package.form", userID, map[string]any{
			"number": number, "public_id": publicID, "questions": len(qs), "file_sha256": sha,
			"include_notes": in.IncludeNotes, "include_attachments": in.IncludeAttachments,
		}); err != nil {
			return err
		}
		pkg, err = qaPackage(ctx, tx, tenderNumber, pid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return pkg, nil
}

// qaPackageInsertErr переводит нарушение уникальности живой версии (запасной путь) в 409.
func qaPackageInsertErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "live_version") {
		return NewQAError(QACodePackageConflict, "Один из вопросов уже входит в другой пакет")
	}
	return fmt.Errorf("tenderQA.FormPackage insert: %w", err)
}

// lockPackage блокирует пакет тендера и проверяет row_version; при расхождении — QA_CONFLICT с актуальной записью.
func lockPackage(ctx context.Context, tx pgx.Tx, tenderNumber, packageID string, rowVersion int) (status string, err error) {
	var rv int
	err = tx.QueryRow(ctx, `SELECT status, row_version FROM public.tender_qa_packages
		WHERE id = $1::uuid AND tender_number = $2 FOR UPDATE`, packageID, tenderNumber).Scan(&status, &rv)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", NewQAError(QACodeNotFound, "Пакет не найден")
	}
	if err != nil {
		return "", fmt.Errorf("tenderQA.lockPackage: %w", err)
	}
	if rv != rowVersion {
		cur, err := qaPackage(ctx, tx, tenderNumber, packageID)
		if err != nil {
			return "", err
		}
		e := NewQAError(QACodeConflict, "Запись изменил другой пользователь")
		e.Current = cur
		return "", e
	}
	return status, nil
}

// SendPackage отмечает сформированный пакет отправленным; не отправленные вопросы пакета (QAUnsentStatuses) → sent.
func (r *TenderQARepo) SendPackage(ctx context.Context, tenderNumber, packageID, userID string, rowVersion int,
	sentDate *time.Time, outgoingRef string) (*QAPackage, error) {
	if !IsQAUUID(packageID) {
		return nil, NewQAError(QACodeNotFound, "Пакет не найден")
	}
	var pkg *QAPackage
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		status, err := lockPackage(ctx, tx, tenderNumber, packageID, rowVersion)
		if err != nil {
			return err
		}
		if status != QAPackageFormed {
			return NewQAError(QACodeInvalidState, "Отметить отправленным можно только сформированный пакет")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.tender_qa_packages
			SET status = 'sent', sent_at = now(), sent_by = NULLIF($2, '')::uuid,
			    sent_date = COALESCE($3::date, CURRENT_DATE), outgoing_ref = NULLIF($4, ''), row_version = row_version + 1
			WHERE id = $1::uuid`, packageID, userID, sentDate, outgoingRef); err != nil {
			return fmt.Errorf("tenderQA.SendPackage update: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE public.tender_qa_questions
			SET status = 'sent', row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($2, '')::uuid
			WHERE status = ANY($3::text[]) AND id IN (
			    SELECT question_id FROM public.tender_qa_package_items WHERE package_id = $1::uuid AND active)`,
			packageID, userID, QAUnsentStatuses)
		if err != nil {
			return fmt.Errorf("tenderQA.SendPackage questions: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "package", packageID, "package.send", userID, map[string]any{
			"questions_sent": tag.RowsAffected(), "outgoing_ref": outgoingRef,
		}); err != nil {
			return err
		}
		pkg, err = qaPackage(ctx, tx, tenderNumber, packageID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return pkg, nil
}

// CancelPackage отменяет сформированный пакет: строки неактивны, вопросы остаются в прежнем статусе.
func (r *TenderQARepo) CancelPackage(ctx context.Context, tenderNumber, packageID, userID string, rowVersion int, reason string) (*QAPackage, error) {
	if !IsQAUUID(packageID) {
		return nil, NewQAError(QACodeNotFound, "Пакет не найден")
	}
	var pkg *QAPackage
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		status, err := lockPackage(ctx, tx, tenderNumber, packageID, rowVersion)
		if err != nil {
			return err
		}
		if status != QAPackageFormed {
			return NewQAError(QACodeInvalidState, "Отменить можно только сформированный пакет (отправленный отменять нельзя)")
		}
		if _, err := tx.Exec(ctx, `UPDATE public.tender_qa_package_items SET active = false WHERE package_id = $1::uuid`, packageID); err != nil {
			return fmt.Errorf("tenderQA.CancelPackage items: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.tender_qa_packages
			SET status = 'cancelled', cancelled_at = now(), cancelled_by = NULLIF($2, '')::uuid, cancel_reason = $3,
			    row_version = row_version + 1
			WHERE id = $1::uuid`, packageID, userID, reason); err != nil {
			return fmt.Errorf("tenderQA.CancelPackage update: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "package", packageID, "package.cancel", userID,
			map[string]any{"reason": reason}); err != nil {
			return err
		}
		pkg, err = qaPackage(ctx, tx, tenderNumber, packageID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return pkg, nil
}

// PackageFile отдаёт сохранённые байты пакета и пишет package.download; nil — файла нет
// (нет пакета в тендере или перенесённый пакет без файла).
func (r *TenderQARepo) PackageFile(ctx context.Context, tenderNumber, packageID, userID string) (*QAPackageDownload, error) {
	if !IsQAUUID(packageID) {
		return nil, nil
	}
	var dl *QAPackageDownload
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		var d QAPackageDownload
		var name, sha *string
		var content []byte
		var key *string
		err := tx.QueryRow(ctx, `
			SELECT file_name, file_sha256, file_content, storage_key FROM public.tender_qa_packages
			WHERE id = $1::uuid AND tender_number = $2`, packageID, tenderNumber).Scan(&name, &sha, &content, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tenderQA.PackageFile: %w", err)
		}
		if (content == nil && key == nil) || name == nil || sha == nil {
			return nil
		}
		d = QAPackageDownload{Name: *name, SHA256: *sha, Content: content, Open: openerFor(r.files, key)}
		dl = &d
		return qaAudit(ctx, tx, tenderNumber, "package", packageID, "package.download", userID,
			map[string]any{"file_sha256": *sha})
	})
	if err != nil {
		return nil, err
	}
	return dl, nil
}
