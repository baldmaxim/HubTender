package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// Подтверждение строк импорта (docs/TENDER_QA.md §7): одна транзакция под блокировкой тендера
// и строк источника; берутся только pending + binding_confirmed + привязанные вопросы + непустой ответ.

type qaConfirmRow struct {
	ID         string
	Locator    string
	Text       string
	PackageID  string
	Proposed   []string
	Kind       string
	MergeInto  string
	Decision   string
	Binding    bool
	SourceKind string
}

type qaQuestionLock struct {
	Seq    int
	Status string
}

// ConfirmImportRows подтверждает выбранные строки источника. Повторный вызов и вторая сессия
// строки со статусом confirmed не трогают — дублей ответов нет.
func (r *TenderQARepo) ConfirmImportRows(ctx context.Context, tenderNumber, userID, sourceID string, rowIDs []string) (*QAConfirmResult, error) {
	res := &QAConfirmResult{SkippedRows: []QAConfirmSkip{}}
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		// Единая очередь на тендер: версии ответов по вопросу считаются max+1 и не должны гоняться
		// между источниками (письмо и xlsx), поэтому блокировка шире блокировки строк.
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		kind, err := lockSource(ctx, tx, tenderNumber, sourceID)
		if err != nil {
			return err
		}
		rows, err := loadConfirmRows(ctx, tx, sourceID, rowIDs)
		if err != nil {
			return err
		}
		found := map[string]bool{}
		for _, row := range rows {
			found[row.ID] = true
		}
		for _, id := range rowIDs {
			if !found[id] {
				res.skip(id, "Строка не найдена в этом источнике")
			}
		}
		qlocks, err := lockProposedQuestions(ctx, tx, tenderNumber, rows)
		if err != nil {
			return err
		}
		for i := range rows {
			rows[i].SourceKind = kind
			if err := confirmOneRow(ctx, tx, tenderNumber, userID, sourceID, rows[i], qlocks, res); err != nil {
				return err
			}
		}
		if err := refreshSourceStatus(ctx, tx, sourceID); err != nil {
			return err
		}
		return qaAudit(ctx, tx, tenderNumber, "source", sourceID, "import.confirm", userID, map[string]any{
			"created": res.Created, "merged": res.Merged, "versions": res.Versions, "skipped": res.Skipped,
		})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (res *QAConfirmResult) skip(rowID, reason string) {
	res.Skipped++
	res.SkippedRows = append(res.SkippedRows, QAConfirmSkip{RowID: rowID, Reason: reason})
}

// loadConfirmRows блокирует запрошенные строки источника в порядке запроса.
func loadConfirmRows(ctx context.Context, tx pgx.Tx, sourceID string, rowIDs []string) ([]qaConfirmRow, error) {
	rs, err := tx.Query(ctx, `
		SELECT r.id::text, r.locator, COALESCE(r.answer_text, ''), COALESCE(r.package_id::text, ''),
		       r.proposed_question_ids::text[], r.answer_kind, COALESCE(r.merge_into_answer_id::text, ''),
		       r.decision, r.binding_confirmed
		FROM public.tender_qa_import_rows r
		WHERE r.source_id = $1::uuid AND r.id = ANY($2::uuid[])
		ORDER BY array_position($2::uuid[], r.id)
		FOR UPDATE OF r`, sourceID, rowIDs)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.Confirm rows: %w", err)
	}
	defer rs.Close()
	var out []qaConfirmRow
	for rs.Next() {
		var row qaConfirmRow
		if err := rs.Scan(&row.ID, &row.Locator, &row.Text, &row.PackageID, &row.Proposed, &row.Kind,
			&row.MergeInto, &row.Decision, &row.Binding); err != nil {
			return nil, fmt.Errorf("tenderQA.Confirm rows scan: %w", err)
		}
		out = append(out, row)
	}
	return out, rs.Err()
}

// lockProposedQuestions блокирует вопросы всех строк (по id — единый порядок) и возвращает их статусы.
func lockProposedQuestions(ctx context.Context, tx pgx.Tx, tenderNumber string, rows []qaConfirmRow) (map[string]qaQuestionLock, error) {
	set := map[string]bool{}
	for _, row := range rows {
		for _, id := range row.Proposed {
			set[id] = true
		}
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	out := map[string]qaQuestionLock{}
	if len(ids) == 0 {
		return out, nil
	}
	qs, err := tx.Query(ctx, `
		SELECT id::text, seq, status FROM public.tender_qa_questions
		WHERE tender_number = $1 AND direction = 'outgoing' AND id = ANY($2::uuid[])
		ORDER BY id FOR UPDATE`, tenderNumber, ids)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.Confirm questions: %w", err)
	}
	defer qs.Close()
	for qs.Next() {
		var id string
		var l qaQuestionLock
		if err := qs.Scan(&id, &l.Seq, &l.Status); err != nil {
			return nil, fmt.Errorf("tenderQA.Confirm questions scan: %w", err)
		}
		out[id] = l
	}
	return out, qs.Err()
}

// confirmOneRow подтверждает одну строку (или записывает причину пропуска).
func confirmOneRow(ctx context.Context, tx pgx.Tx, tenderNumber, userID, sourceID string, row qaConfirmRow,
	qlocks map[string]qaQuestionLock, res *QAConfirmResult) error {
	switch {
	case row.Decision != "pending":
		res.skip(row.ID, "Строка уже обработана")
		return nil
	case !row.Binding || len(row.Proposed) == 0:
		res.skip(row.ID, "Привязка к вопросу не подтверждена")
		return nil
	case strings.TrimSpace(row.Text) == "":
		res.skip(row.ID, "Пустой ответ")
		return nil
	}
	for _, qid := range row.Proposed {
		if _, ok := qlocks[qid]; !ok {
			res.skip(row.ID, "Вопрос не найден в этом тендере или не является исходящим")
			return nil
		}
	}

	hash := qamatch.TextHash(row.Text)
	answerID, merged := "", false
	if row.MergeInto != "" {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answers WHERE id = $1::uuid AND tender_number = $2)`,
			row.MergeInto, tenderNumber).Scan(&ok); err != nil {
			return fmt.Errorf("tenderQA.Confirm merge target: %w", err)
		}
		if !ok {
			res.skip(row.ID, "Ответ для объединения не найден")
			return nil
		}
		answerID, merged = row.MergeInto, true
	} else if row.Text != QAImagePlaceholder {
		same, err := sameLatestAnswer(ctx, tx, row.Proposed, hash)
		if err != nil {
			return err
		}
		answerID, merged = same, same != ""
	}

	if answerID == "" {
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.tender_qa_answers
				(tender_number, text, text_hash, kind, answer_date, received_at, confirmed_at, confirmed_by, package_id)
			SELECT $1, $2, $3, $4,
			       (CASE WHEN s.kind = 'email' THEN COALESCE(s.email_date, s.received_at, s.created_at) ELSE s.created_at END
			        AT TIME ZONE 'Europe/Moscow')::date,
			       s.received_at, now(), NULLIF($5, '')::uuid, NULLIF($6, '')::uuid
			FROM public.tender_qa_sources s WHERE s.id = $7::uuid
			RETURNING id::text`,
			tenderNumber, row.Text, hash, row.Kind, userID, row.PackageID, sourceID).Scan(&answerID); err != nil {
			return fmt.Errorf("tenderQA.Confirm answer: %w", err)
		}
		res.Created++
	} else {
		res.Merged++
	}

	// Объединение по совпавшему хэшу вопросам ничего не добавляет: у каждого такой ответ уже последний.
	needLink := !merged || row.MergeInto != ""
	for _, qid := range row.Proposed {
		if needLink {
			linked, err := answerLinked(ctx, tx, answerID, qid)
			if err != nil {
				return err
			}
			if !linked {
				superseded, err := linkQuestionAnswer(ctx, tx, answerID, qid)
				if err != nil {
					return err
				}
				if superseded {
					res.Versions++
				}
			}
		}
		next, err := advanceAnsweredStatus(ctx, tx, userID, qid, row.Kind, qlocks[qid].Status)
		if err != nil {
			return err
		}
		ql := qlocks[qid]
		ql.Status = next // следующая строка того же вызова должна видеть новый статус (answered не понижается)
		qlocks[qid] = ql
		if err := qaAudit(ctx, tx, tenderNumber, "question", qid, "import.confirm", userID, map[string]any{
			"answer_id": answerID, "source_id": sourceID, "locator": row.Locator, "merged": merged,
		}); err != nil {
			return err
		}
	}

	fragment := ""
	if row.SourceKind == QASourceEmail {
		fragment = row.Text
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.tender_qa_answer_sources (answer_id, source_id, locator, fragment)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, ''))
		ON CONFLICT (answer_id, source_id, locator) DO NOTHING`, answerID, sourceID, row.Locator, fragment); err != nil {
		return fmt.Errorf("tenderQA.Confirm answer source: %w", err)
	}
	if err := moveRowImages(ctx, tx, row.ID, answerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.tender_qa_import_rows
		SET decision = 'confirmed', confirmed_answer_id = $2::uuid, updated_at = now()
		WHERE id = $1::uuid`, row.ID, answerID); err != nil {
		return fmt.Errorf("tenderQA.Confirm row: %w", err)
	}
	return nil
}

// sameLatestAnswer: если у ВСЕХ вопросов последний ответ имеет этот хэш — id последнего ответа первого вопроса.
func sameLatestAnswer(ctx context.Context, tx pgx.Tx, questionIDs []string, hash string) (string, error) {
	first := ""
	for _, qid := range questionIDs {
		var aid, h string
		err := tx.QueryRow(ctx, `
			SELECT a.id::text, a.text_hash FROM public.tender_qa_answer_questions aq
			JOIN public.tender_qa_answers a ON a.id = aq.answer_id
			WHERE aq.question_id = $1::uuid ORDER BY aq.version_no DESC LIMIT 1`, qid).Scan(&aid, &h)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && h != hash) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("tenderQA.Confirm latest answer: %w", err)
		}
		if first == "" {
			first = aid
		}
	}
	return first, nil
}

func answerLinked(ctx context.Context, tx pgx.Tx, answerID, questionID string) (bool, error) {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answer_questions
		WHERE answer_id = $1::uuid AND question_id = $2::uuid)`, answerID, questionID).Scan(&ok); err != nil {
		return false, fmt.Errorf("tenderQA.Confirm linked: %w", err)
	}
	return ok, nil
}

// linkQuestionAnswer добавляет ответ вопросу следующей версией; supersedes — прежний последний ответ вопроса.
func linkQuestionAnswer(ctx context.Context, tx pgx.Tx, answerID, questionID string) (bool, error) {
	var prev *string
	var prevNo int
	err := tx.QueryRow(ctx, `
		SELECT answer_id::text, version_no FROM public.tender_qa_answer_questions
		WHERE question_id = $1::uuid ORDER BY version_no DESC LIMIT 1`, questionID).Scan(&prev, &prevNo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("tenderQA.Confirm previous answer: %w", err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		prev, prevNo = nil, 0
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.tender_qa_answer_questions (answer_id, question_id, version_no, supersedes_answer_id)
		VALUES ($1::uuid, $2::uuid, $3, $4::uuid)`, answerID, questionID, prevNo+1, prev); err != nil {
		return false, fmt.Errorf("tenderQA.Confirm link: %w", err)
	}
	return prev != nil, nil
}

// advanceAnsweredStatus: ответ пришёл — значит вопрос был задан, поэтому draft/review считаются ready
// (иначе вопрос с ответом остался бы «Без ответа»). Дальше обычная логика advanceQuestionStatus;
// closed/withdrawn не меняются.
func advanceAnsweredStatus(ctx context.Context, tx pgx.Tx, userID, questionID, kind, current string) (string, error) {
	effective := current
	if current == QAStatusDraft || current == QAStatusReview {
		effective = QAStatusReady
	}
	return advanceQuestionStatus(ctx, tx, userID, questionID, kind, effective)
}

// advanceQuestionStatus: full → answered, partial → partial (answered не понижается);
// только для ready/sent/partial/answered — закрытые, снятые и непроверенные вопросы статус не меняют.
func advanceQuestionStatus(ctx context.Context, tx pgx.Tx, userID, questionID, kind, current string) (string, error) {
	switch current {
	case QAStatusReady, QAStatusSent, QAStatusPartial, QAStatusAnswered:
	default:
		return current, nil
	}
	next := QAStatusAnswered
	if kind == "partial" {
		next = QAStatusPartial
		if current == QAStatusAnswered {
			return current, nil
		}
	}
	if next == current {
		return current, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.tender_qa_questions
		SET status = $2, row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($3, '')::uuid
		WHERE id = $1::uuid`, questionID, next, userID); err != nil {
		return current, fmt.Errorf("tenderQA.Confirm question status: %w", err)
	}
	return next, nil
}

// moveRowImages переназначает картинки строки на ответ; дубль по sha256 у ответа не создаётся.
func moveRowImages(ctx context.Context, tx pgx.Tx, rowID, answerID string) error {
	if err := qaDeleteAttachmentRows(ctx, tx, `
		DELETE FROM public.tender_qa_attachments a
		WHERE a.owner_type = 'import_row' AND a.owner_id = $1::uuid
		  AND EXISTS (SELECT 1 FROM public.tender_qa_attachments b
		              WHERE b.owner_type = 'answer' AND b.owner_id = $2::uuid AND b.sha256 = a.sha256)
		RETURNING a.storage_key`,
		rowID, answerID); err != nil {
		return fmt.Errorf("tenderQA.Confirm images dedupe: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.tender_qa_attachments SET owner_type = 'answer', owner_id = $2::uuid
		WHERE owner_type = 'import_row' AND owner_id = $1::uuid`, rowID, answerID); err != nil {
		return fmt.Errorf("tenderQA.Confirm images move: %w", err)
	}
	return nil
}
