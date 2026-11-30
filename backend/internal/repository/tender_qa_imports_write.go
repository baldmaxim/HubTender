package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/storage"
)

// Запись источников и строк предпросмотра (docs/TENDER_QA.md §3, §5, §6).

// CreateSource сохраняет источник; повтор того же содержимого (tender, kind, content_sha256)
// возвращает прежний источник и duplicate=true. received_at по умолчанию — момент загрузки.
func (r *TenderQARepo) CreateSource(ctx context.Context, tenderNumber, userID string, in QASourceInput) (string, bool, error) {
	var id string
	duplicate := false
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		ft := qaFilesFor(tx)
		content, key := in.FileContent, (*string)(nil)
		if len(in.FileContent) > 0 {
			var perr error
			if content, key, perr = ft.store(ctx, storage.AreaQASources, tenderNumber, in.FileName, qaXlsxMime, in.FileContent); perr != nil {
				return perr
			}
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO public.tender_qa_sources
				(tender_number, kind, content_sha256, file_content, storage_key, file_name, file_sha256,
				 email_from, email_subject, email_date, received_at, email_message_id, email_link, email_text, created_by)
			VALUES ($1, $2, $3, $4, $14, NULLIF($5, ''), CASE WHEN $2 = 'xlsx' THEN $3 END,
			        NULLIF($6, ''), NULLIF($7, ''), $8, COALESCE($9, now()), NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''),
			        NULLIF($13, '')::uuid)
			ON CONFLICT (tender_number, kind, content_sha256) DO NOTHING
			RETURNING id::text`,
			tenderNumber, in.Kind, in.ContentSHA256, content, in.FileName,
			in.EmailFrom, in.EmailSubject, in.EmailDate, in.ReceivedAt, in.EmailMessageID, in.EmailLink, in.EmailText,
			userID, key).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			duplicate = true
			if key != nil {
				ft.discard(*key) // повтор файла: строка уже есть, новый объект не нужен
			}
			if err := tx.QueryRow(ctx, `SELECT id::text FROM public.tender_qa_sources
				WHERE tender_number = $1 AND kind = $2 AND content_sha256 = $3`,
				tenderNumber, in.Kind, in.ContentSHA256).Scan(&id); err != nil {
				return fmt.Errorf("tenderQA.CreateSource existing: %w", err)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("tenderQA.CreateSource: %w", err)
		}
		details := map[string]any{"kind": in.Kind}
		if in.FileName != "" {
			details["file_name"] = in.FileName
		}
		return qaAudit(ctx, tx, tenderNumber, "source", id, "import.source", userID, details)
	})
	if err != nil {
		return "", false, err
	}
	return id, duplicate, nil
}

// GetImportDetail — источник со строками (после записи) для ответа API.
func (r *TenderQARepo) GetImportDetail(ctx context.Context, tenderNumber, sourceID string) (*QAImportDetail, error) {
	return getImportDetail(ctx, r.pool, tenderNumber, sourceID)
}

// lockSource блокирует источник тендера (xlsx/email); QA_NOT_FOUND, если его нет.
func lockSource(ctx context.Context, tx pgx.Tx, tenderNumber, sourceID string) (kind string, err error) {
	if !IsQAUUID(sourceID) {
		return "", NewQAError(QACodeNotFound, "Источник не найден")
	}
	err = tx.QueryRow(ctx, `SELECT kind FROM public.tender_qa_sources
		WHERE id = $1::uuid AND tender_number = $2 AND kind IN ('xlsx', 'email') FOR UPDATE`,
		sourceID, tenderNumber).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", NewQAError(QACodeNotFound, "Источник не найден")
	}
	if err != nil {
		return "", fmt.Errorf("tenderQA.lockSource: %w", err)
	}
	return kind, nil
}

// refreshSourceStatus: источник confirmed, когда не осталось строк, требующих решения
// (pending/deferred, кроме пустых ответов), и строки вообще есть.
func refreshSourceStatus(ctx context.Context, tx pgx.Tx, sourceID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE public.tender_qa_sources s
		SET status = n.status, row_version = s.row_version + 1
		FROM (
			SELECT CASE
			    WHEN NOT EXISTS (SELECT 1 FROM public.tender_qa_import_rows WHERE source_id = $1::uuid) THEN 'draft'
			    WHEN EXISTS (SELECT 1 FROM public.tender_qa_import_rows r WHERE r.source_id = $1::uuid AND `+qaRowOpenCond+`) THEN 'draft'
			    ELSE 'confirmed' END AS status
		) n
		WHERE s.id = $1::uuid AND s.status <> n.status`, sourceID); err != nil {
		return fmt.Errorf("tenderQA.refreshSourceStatus: %w", err)
	}
	return nil
}

// ReplaceImportRows пересобирает pending-строки источника: удаляет pending-строки и их картинки,
// строит новые через build (данные ТОЛЬКО этого тендера), вставляет с ON CONFLICT DO NOTHING —
// уже подтверждённые/отложенные строки с тем же локатором переживают повторный разбор.
func (r *TenderQARepo) ReplaceImportRows(ctx context.Context, tenderNumber, userID, sourceID string, upd QAParseSourceUpdate,
	build func(*QAMatchContext) (*QAParseResult, error)) error {
	return r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if _, err := lockSource(ctx, tx, tenderNumber, sourceID); err != nil {
			return err
		}
		mc, err := loadMatchContext(ctx, tx, tenderNumber)
		if err != nil {
			return err
		}
		res, err := build(mc)
		if err != nil {
			return err
		}
		if err := qaDeleteAttachmentRows(ctx, tx, `
			DELETE FROM public.tender_qa_attachments
			WHERE tender_number = $1 AND owner_type = 'import_row' AND owner_id IN (
			    SELECT id FROM public.tender_qa_import_rows WHERE source_id = $2::uuid AND decision = 'pending')
			RETURNING storage_key`,
			tenderNumber, sourceID); err != nil {
			return fmt.Errorf("tenderQA.ReplaceImportRows images: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.tender_qa_import_rows WHERE source_id = $1::uuid AND decision = 'pending'`,
			sourceID); err != nil {
			return fmt.Errorf("tenderQA.ReplaceImportRows delete: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.tender_qa_sources
			SET sheet_name = COALESCE($2, sheet_name), header_row = COALESCE($3, header_row),
			    column_map = COALESCE($4::jsonb, column_map), package_id = NULLIF($5, '')::uuid, row_version = row_version + 1
			WHERE id = $1::uuid`, sourceID, upd.SheetName, upd.HeaderRow, upd.ColumnMap, res.PackageID); err != nil {
			return fmt.Errorf("tenderQA.ReplaceImportRows source: %w", err)
		}
		inserted := 0
		for _, d := range res.Rows {
			ok, err := insertImportRow(ctx, tx, tenderNumber, userID, sourceID, d)
			if err != nil {
				return err
			}
			if ok {
				inserted++
			}
		}
		if err := refreshSourceStatus(ctx, tx, sourceID); err != nil {
			return err
		}
		return qaAudit(ctx, tx, tenderNumber, "source", sourceID, "import.parse", userID,
			map[string]any{"rows": inserted, "package_id": res.PackageID})
	})
}

func insertImportRow(ctx context.Context, tx pgx.Tx, tenderNumber, userID, sourceID string, d QAImportRowDraft) (bool, error) {
	cands := d.Candidates
	if cands == nil {
		cands = []QAImportCandidate{}
	}
	candJSON, err := json.Marshal(cands)
	if err != nil {
		return false, fmt.Errorf("tenderQA.insertImportRow candidates: %w", err)
	}
	proposed := d.Proposed
	if proposed == nil {
		proposed = []string{}
	}
	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.tender_qa_import_rows
			(source_id, locator, raw, form_no, external_id, question_text, ref_text, answer_text, package_id,
			 proposed_question_ids, candidates, match_result, match_reason, binding_confirmed)
		VALUES ($1::uuid, $2, $3::jsonb, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, '')::uuid,
		        $10::uuid[], $11::jsonb, $12, $13, $14)
		ON CONFLICT (source_id, locator) DO NOTHING
		RETURNING id::text`,
		sourceID, d.Locator, d.Raw, d.FormNo, d.ExternalID, d.QuestionText, d.RefText, d.AnswerText, d.PackageID,
		proposed, candJSON, d.Result, d.Reason, d.Binding).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("tenderQA.insertImportRow: %w", err)
	}
	for _, img := range d.Images {
		content, key, err := qaFilesFor(tx).store(ctx, storage.AreaQAAttachments, tenderNumber, img.FileName, img.Mime, img.Content)
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tender_qa_attachments
				(tender_number, owner_type, owner_id, file_name, mime, size_bytes, sha256, content, storage_key, is_external, origin, created_by)
			VALUES ($1, 'import_row', $2::uuid, $3, $4, $5, $6, $7, $8, false, $9, NULLIF($10, '')::uuid)`,
			tenderNumber, id, img.FileName, img.Mime, len(img.Content), img.SHA256, content, key, img.Origin, userID); err != nil {
			return false, fmt.Errorf("tenderQA.insertImportRow image: %w", err)
		}
	}
	return true, nil
}

// PatchImportRow — правка строки координатором: привязка вопросов (→ binding_confirmed),
// решение, вид ответа, пакет, «тот же ответ, что…». Подтверждённая строка не меняется.
func (r *TenderQARepo) PatchImportRow(ctx context.Context, tenderNumber, userID, sourceID, rowID string, p QAImportRowPatch) (*QAImportRow, error) {
	if !IsQAUUID(rowID) {
		return nil, NewQAError(QACodeNotFound, "Строка не найдена")
	}
	var out *QAImportRow
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if _, err := lockSource(ctx, tx, tenderNumber, sourceID); err != nil {
			return err
		}
		var decision string
		var reason *string
		err := tx.QueryRow(ctx, `
			SELECT decision, match_reason FROM public.tender_qa_import_rows
			WHERE id = $1::uuid AND source_id = $2::uuid FOR UPDATE`, rowID, sourceID).Scan(&decision, &reason)
		if errors.Is(err, pgx.ErrNoRows) {
			return NewQAError(QACodeNotFound, "Строка не найдена")
		}
		if err != nil {
			return fmt.Errorf("tenderQA.PatchImportRow lock: %w", err)
		}
		if decision == "confirmed" {
			return NewQAError(QACodeInvalidState, "Строка уже подтверждена и не меняется")
		}
		set := []string{}
		args := []any{rowID}
		add := func(col string, v any, tmpl string) {
			args = append(args, v)
			set = append(set, col+" = "+strings.ReplaceAll(tmpl, "$$", fmt.Sprintf("$%d", len(args))))
		}
		if p.QuestionIDs != nil {
			ids := *p.QuestionIDs
			if ids == nil {
				ids = []string{}
			}
			if err := validateBindQuestions(ctx, tx, tenderNumber, ids); err != nil {
				return err
			}
			add("proposed_question_ids", ids, "$$::uuid[]")
			add("binding_confirmed", len(ids) > 0, "$$")
			if len(ids) > 0 {
				add("match_reason", qaManualReason(reason), "$$")
			}
		}
		if p.Decision != nil {
			add("decision", *p.Decision, "$$")
		}
		if p.AnswerKind != nil {
			add("answer_kind", *p.AnswerKind, "$$")
		}
		if p.SetPackage {
			if p.PackageID != "" {
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_packages
					WHERE id = $1::uuid AND tender_number = $2)`, p.PackageID, tenderNumber).Scan(&ok); err != nil {
					return fmt.Errorf("tenderQA.PatchImportRow package: %w", err)
				}
				if !ok {
					return NewQAError(QACodeValidation, "Пакет не найден в этом тендере")
				}
			}
			add("package_id", p.PackageID, "NULLIF($$, '')::uuid")
		}
		if p.SetMerge {
			if p.MergeIntoAnswerID != "" {
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answers
					WHERE id = $1::uuid AND tender_number = $2)`, p.MergeIntoAnswerID, tenderNumber).Scan(&ok); err != nil {
					return fmt.Errorf("tenderQA.PatchImportRow answer: %w", err)
				}
				if !ok {
					return NewQAError(QACodeValidation, "Ответ для объединения не найден в этом тендере")
				}
			}
			add("merge_into_answer_id", p.MergeIntoAnswerID, "NULLIF($$, '')::uuid")
		}
		if len(set) > 0 {
			sql := "UPDATE public.tender_qa_import_rows SET " + strings.Join(set, ", ") + ", updated_at = now() WHERE id = $1::uuid"
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				return fmt.Errorf("tenderQA.PatchImportRow update: %w", err)
			}
		}
		if err := refreshSourceStatus(ctx, tx, sourceID); err != nil {
			return err
		}
		if err := qaAudit(ctx, tx, tenderNumber, "source", sourceID, "import.row_update", userID,
			map[string]any{"row_id": rowID, "fields": len(set)}); err != nil {
			return err
		}
		rows, err := qaImportRows(ctx, tx, tenderNumber, sourceID, []string{rowID})
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			out = &rows[0]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// qaManualReason дописывает к причине сопоставления «привязано вручную» (один раз).
func qaManualReason(reason *string) string {
	const mark = "привязано вручную"
	if reason == nil || *reason == "" {
		return mark
	}
	if strings.HasSuffix(*reason, mark+")") || strings.HasSuffix(*reason, mark) {
		return *reason
	}
	return *reason + " (" + mark + ")"
}

// validateBindQuestions: вопросы существуют в ЭТОМ тендере и исходящие (иначе 422).
func validateBindQuestions(ctx context.Context, q Querier, tenderNumber string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if !IsQAUUID(id) {
			return NewQAError(QACodeValidation, "question_ids: ожидаются UUID")
		}
	}
	rows, err := q.Query(ctx, `SELECT id::text, seq, direction FROM public.tender_qa_questions
		WHERE tender_number = $1 AND id = ANY($2::uuid[])`, tenderNumber, ids)
	if err != nil {
		return fmt.Errorf("tenderQA.validateBindQuestions: %w", err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var id, dir string
		var seq int
		if err := rows.Scan(&id, &seq, &dir); err != nil {
			return fmt.Errorf("tenderQA.validateBindQuestions scan: %w", err)
		}
		if dir != QADirectionOutgoing {
			return NewQAError(QACodeValidation, fmt.Sprintf("Вопрос В-%d — вопрос заказчика, ответ к нему привязать нельзя", seq))
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if !found[strings.ToLower(id)] {
			return NewQAError(QACodeValidation, "Вопрос не найден в этом тендере")
		}
	}
	return nil
}
