package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Уточнения по ТЗ и проверки расчёта.

// Колонки уточнения, которые разрешено задавать из сервиса.
var qaClarificationSettable = map[string]bool{
	"kind": true, "section": true, "appendix": true, "clause": true, "original_text": true,
	"proposed_text": true, "rationale": true, "required_text": true, "document_ref": true,
	"responsible_id": true, "responsible_name": true, "exec_status": true, "note": true,
	"pricing_note": true, "legend": true,
}

const qaClarificationSelect = `
	SELECT c.id::text, c.tender_number, c.seq, c.kind, c.section, c.appendix, c.clause, c.original_text,
	       c.proposed_text, c.rationale, c.required_text, c.document_ref, c.responsible_id::text,
	       COALESCE(u.full_name, c.responsible_name), c.exec_status, c.note, c.pricing_note, c.legend,
	       c.is_legacy, c.legacy_number, c.legacy_sheet, c.needs_review,
	       c.row_version, c.created_at, c.created_by::text, c.updated_at, c.updated_by::text
	FROM public.tender_qa_clarifications c
	LEFT JOIN public.users u ON u.id = c.responsible_id`

func scanQAClarification(row pgx.Row) (QAClarification, error) {
	var c QAClarification
	err := row.Scan(&c.ID, &c.TenderNumber, &c.Seq, &c.Kind, &c.Section, &c.Appendix, &c.Clause, &c.OriginalText,
		&c.ProposedText, &c.Rationale, &c.RequiredText, &c.DocumentRef, &c.ResponsibleID, &c.ResponsibleName,
		&c.ExecStatus, &c.Note, &c.PricingNote, &c.Legend, &c.IsLegacy, &c.LegacyNumber, &c.LegacySheet,
		&c.NeedsReview, &c.RowVersion, &c.CreatedAt, &c.CreatedBy, &c.UpdatedAt, &c.UpdatedBy)
	c.Links = []QAClarificationLink{}
	return c, err
}

// clarifications загружает уточнения тендера (ids != nil — только их) со связями.
func clarifications(ctx context.Context, q Querier, tenderNumber string, ids []string, kind, execStatus, query string) ([]QAClarification, error) {
	where := []string{"c.tender_number = $1"}
	args := []any{tenderNumber}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$$", "$"+strconv.Itoa(len(args))))
	}
	if ids != nil {
		add("c.id = ANY($$::uuid[])", ids)
	}
	if kind != "" {
		add("c.kind = $$", kind)
	}
	if execStatus != "" {
		add("c.exec_status = $$", execStatus)
	}
	if s := strings.TrimSpace(query); s != "" {
		args = append(args, "%"+qaEscapeLike(s)+"%")
		p := "$" + strconv.Itoa(len(args))
		where = append(where, `(c.section ILIKE `+p+` OR c.appendix ILIKE `+p+` OR c.clause ILIKE `+p+
			` OR c.original_text ILIKE `+p+` OR c.proposed_text ILIKE `+p+` OR c.required_text ILIKE `+p+
			` OR c.rationale ILIKE `+p+`)`)
	}
	rows, err := q.Query(ctx, qaClarificationSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY c.seq", args...)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.clarifications: %w", err)
	}
	out := []QAClarification{}
	for rows.Next() {
		c, err := scanQAClarification(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.clarifications scan: %w", err)
		}
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	idx := make(map[string]int, len(out))
	cids := make([]string, 0, len(out))
	for i := range out {
		idx[out[i].ID] = i
		cids = append(cids, out[i].ID)
	}
	lrows, err := q.Query(ctx, `
		SELECT l.clarification_id::text, l.id::text, l.question_id::text, qq.seq, l.answer_id::text
		FROM public.tender_qa_clarification_links l
		JOIN public.tender_qa_questions qq ON qq.id = l.question_id
		WHERE l.clarification_id = ANY($1::uuid[])
		ORDER BY qq.seq`, cids)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.clarifications links: %w", err)
	}
	defer lrows.Close()
	for lrows.Next() {
		var cid string
		var l QAClarificationLink
		if err := lrows.Scan(&cid, &l.ID, &l.QuestionID, &l.QuestionSeq, &l.AnswerID); err != nil {
			return nil, fmt.Errorf("tenderQA.clarifications links scan: %w", err)
		}
		c := &out[idx[cid]]
		c.Links = append(c.Links, l)
	}
	return out, lrows.Err()
}

func clarification(ctx context.Context, q Querier, tenderNumber, id string) (*QAClarification, error) {
	if !IsQAUUID(id) {
		return nil, nil
	}
	list, err := clarifications(ctx, q, tenderNumber, []string{id}, "", "", "")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// ListClarifications — уточнения тендера с фильтрами.
func (r *TenderQARepo) ListClarifications(ctx context.Context, tenderNumber, kind, execStatus, query string) ([]QAClarification, error) {
	return clarifications(ctx, r.pool, tenderNumber, nil, kind, execStatus, query)
}

// GetClarification — одно уточнение; nil — нет в тендере.
func (r *TenderQARepo) GetClarification(ctx context.Context, tenderNumber, id string) (*QAClarification, error) {
	return clarification(ctx, r.pool, tenderNumber, id)
}

// CreateClarification создаёт уточнение (номер — под advisory-блокировкой тендера).
func (r *TenderQARepo) CreateClarification(ctx context.Context, tenderNumber, userID string, fields map[string]any) (*QAClarification, error) {
	var out *QAClarification
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		if err := qaValidateRefs(ctx, tx, tenderNumber, "", fields); err != nil {
			return err
		}
		seq, err := qaNextSeq(ctx, tx, qaSeqClarifications, tenderNumber)
		if err != nil {
			return err
		}
		cols := []string{"tender_number", "seq", "created_by", "updated_by"}
		phs := []string{"$1", "$2", "NULLIF($3, '')::uuid", "NULLIF($3, '')::uuid"}
		cols, phs, args, err := qaAppendInsertFields(fields, qaClarificationSettable, cols, phs, []any{tenderNumber, seq, userID})
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO public.tender_qa_clarifications (`+strings.Join(cols, ", ")+`)
			VALUES (`+strings.Join(phs, ", ")+`) RETURNING id::text`, args...).Scan(&id); err != nil {
			return fmt.Errorf("tenderQA.CreateClarification insert: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "clarification", id, "clarification.create", userID,
			map[string]any{"seq": seq, "kind": fields["kind"]}); err != nil {
			return err
		}
		out, err = clarification(ctx, tx, tenderNumber, id)
		return err
	})
	return out, err
}

// lockClarification блокирует уточнение; нет в тендере — QA_NOT_FOUND.
func lockClarification(ctx context.Context, tx pgx.Tx, tenderNumber, id string) (rowVersion int, createdBy string, err error) {
	if !IsQAUUID(id) {
		return 0, "", NewQAError(QACodeNotFound, "Уточнение не найдено")
	}
	var cb *string
	err = tx.QueryRow(ctx, `SELECT row_version, created_by::text FROM public.tender_qa_clarifications
		WHERE id = $1::uuid AND tender_number = $2 FOR UPDATE`, id, tenderNumber).Scan(&rowVersion, &cb)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", NewQAError(QACodeNotFound, "Уточнение не найдено")
	}
	if err != nil {
		return 0, "", fmt.Errorf("tenderQA.lockClarification: %w", err)
	}
	if cb != nil {
		createdBy = *cb
	}
	return rowVersion, createdBy, nil
}

func clarificationConflict(ctx context.Context, tx pgx.Tx, tenderNumber, id string) error {
	cur, err := clarification(ctx, tx, tenderNumber, id)
	if err != nil {
		return err
	}
	e := NewQAError(QACodeConflict, "Запись изменил другой пользователь")
	e.Current = cur
	return e
}

// UpdateClarification правит поля уточнения с проверкой row_version.
func (r *TenderQARepo) UpdateClarification(ctx context.Context, tenderNumber, id, userID string, rowVersion int, fields map[string]any) (*QAClarification, error) {
	var out *QAClarification
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		cur, _, err := lockClarification(ctx, tx, tenderNumber, id)
		if err != nil {
			return err
		}
		if cur != rowVersion {
			return clarificationConflict(ctx, tx, tenderNumber, id)
		}
		if err := qaValidateRefs(ctx, tx, tenderNumber, "", fields); err != nil {
			return err
		}
		args := []any{id, userID}
		set, err := qaSetClause(fields, qaClarificationSettable, &args)
		if err != nil {
			return err
		}
		if set != "" {
			set += ", "
		}
		if _, err := tx.Exec(ctx, `UPDATE public.tender_qa_clarifications SET `+set+
			`row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($2, '')::uuid
			WHERE id = $1::uuid`, args...); err != nil {
			return fmt.Errorf("tenderQA.UpdateClarification: %w", err)
		}
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "clarification", id, "clarification.update", userID,
			map[string]any{"fields": keys}); err != nil {
			return err
		}
		out, err = clarification(ctx, tx, tenderNumber, id)
		return err
	})
	return out, err
}

// DeleteClarification удаляет уточнение. rowVersion > 0 — проверить версию;
// authorize получает автора записи и решает, можно ли удалять.
func (r *TenderQARepo) DeleteClarification(ctx context.Context, tenderNumber, id, userID string, rowVersion int,
	authorize func(createdBy string) error) error {
	return r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		cur, createdBy, err := lockClarification(ctx, tx, tenderNumber, id)
		if err != nil {
			return err
		}
		if err := authorize(createdBy); err != nil {
			return err
		}
		if rowVersion > 0 && cur != rowVersion {
			return clarificationConflict(ctx, tx, tenderNumber, id)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.tender_qa_clarifications WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("tenderQA.DeleteClarification: %w", err)
		}
		return qaAudit(ctx, tx, tenderNumber, "clarification", id, "clarification.delete", userID, nil)
	})
}

// QAClarificationLinkInput — связь уточнения с вопросом (и ответом).
type QAClarificationLinkInput struct {
	QuestionID string
	AnswerID   string
}

// ReplaceClarificationLinks заменяет набор связей уточнения. Вопросы и ответы —
// только этого тендера; ответ должен относиться к указанному вопросу.
func (r *TenderQARepo) ReplaceClarificationLinks(ctx context.Context, tenderNumber, id, userID string, links []QAClarificationLinkInput) (*QAClarification, error) {
	var out *QAClarification
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if _, _, err := lockClarification(ctx, tx, tenderNumber, id); err != nil {
			return err
		}
		keep := make([]string, 0, len(links))
		for _, l := range links {
			if !IsQAUUID(l.QuestionID) || (l.AnswerID != "" && !IsQAUUID(l.AnswerID)) {
				return NewQAError(QACodeValidation, "Некорректный идентификатор в связях")
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_questions
				WHERE id = $1::uuid AND tender_number = $2)`, l.QuestionID, tenderNumber).Scan(&ok); err != nil {
				return fmt.Errorf("tenderQA.ReplaceLinks question: %w", err)
			}
			if !ok {
				return NewQAError(QACodeValidation, "Вопрос связи не найден в этом тендере")
			}
			if l.AnswerID != "" {
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answer_questions aq
					JOIN public.tender_qa_answers a ON a.id = aq.answer_id
					WHERE aq.answer_id = $1::uuid AND aq.question_id = $2::uuid AND a.tender_number = $3)`,
					l.AnswerID, l.QuestionID, tenderNumber).Scan(&ok); err != nil {
					return fmt.Errorf("tenderQA.ReplaceLinks answer: %w", err)
				}
				if !ok {
					return NewQAError(QACodeValidation, "Ответ не относится к указанному вопросу")
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.tender_qa_clarification_links (clarification_id, question_id, answer_id)
				VALUES ($1::uuid, $2::uuid, NULLIF($3, '')::uuid)
				ON CONFLICT (clarification_id, question_id) DO UPDATE SET answer_id = EXCLUDED.answer_id`,
				id, l.QuestionID, l.AnswerID); err != nil {
				return fmt.Errorf("tenderQA.ReplaceLinks upsert: %w", err)
			}
			keep = append(keep, l.QuestionID)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.tender_qa_clarification_links
			WHERE clarification_id = $1::uuid AND NOT (question_id = ANY($2::uuid[]))`, id, keep); err != nil {
			return fmt.Errorf("tenderQA.ReplaceLinks delete: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "clarification", id, "clarification.link", userID,
			map[string]any{"question_ids": keep}); err != nil {
			return err
		}
		var err error
		out, err = clarification(ctx, tx, tenderNumber, id)
		return err
	})
	return out, err
}

// CreateQuestionFromClarification создаёт вопрос (draft) и связывает его с уточнением.
func (r *TenderQARepo) CreateQuestionFromClarification(ctx context.Context, tenderNumber, id, userID string, in QAQuestionCreate) (*QAQuestionItem, *QAClarification, error) {
	var item *QAQuestionItem
	var clar *QAClarification
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		if _, _, err := lockClarification(ctx, tx, tenderNumber, id); err != nil {
			return err
		}
		qid, err := createQuestionTx(ctx, tx, tenderNumber, userID, in)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.tender_qa_clarification_links (clarification_id, question_id)
			VALUES ($1::uuid, $2::uuid)`, id, qid); err != nil {
			return fmt.Errorf("tenderQA.CreateQuestionFromClarification link: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, "clarification", id, "clarification.link", userID,
			map[string]any{"question_id": qid, "created_question": true}); err != nil {
			return err
		}
		if item, err = questionItem(ctx, tx, tenderNumber, qid); err != nil {
			return err
		}
		clar, err = clarification(ctx, tx, tenderNumber, id)
		return err
	})
	return item, clar, err
}
