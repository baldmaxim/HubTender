package repository

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Чтение вопросов: единый вид QAQuestionItem для списка, создания, правки,
// действий и тела current ошибки QA_CONFLICT.

const qaQuestionSelect = `
	SELECT q.id::text, q.tender_number, q.seq, q.direction, q.status, q.current_version,
	       q.author_id::text, au.full_name, q.responsible_id::text, COALESCE(ru.full_name, q.responsible_name),
	       cv.text, q.section, q.doc_cipher, q.doc_sheet, q.basis, q.doc_link, q.external_note, q.internal_note,
	       q.parent_question_id::text, q.client_position_id::text, cp.position_number, cp.work_name,
	       q.decision_text, q.decision_by::text, du.full_name, q.decision_at, q.acknowledged,
	       q.accounted_in_calc, q.accounted_at, q.accounted_by::text, q.accounted_note,
	       q.return_reason, q.withdraw_reason, q.closed_at, q.closed_by::text,
	       q.is_legacy, q.legacy_number, q.legacy_sheet, q.needs_review,
	       q.row_version, q.created_at, q.created_by::text, q.updated_at, q.updated_by::text
	FROM public.tender_qa_questions q
	JOIN public.tender_qa_question_versions cv ON cv.question_id = q.id AND cv.version_no = q.current_version
	LEFT JOIN public.users au ON au.id = q.author_id
	LEFT JOIN public.users ru ON ru.id = q.responsible_id
	LEFT JOIN public.users du ON du.id = q.decision_by
	LEFT JOIN public.client_positions cp ON cp.id = q.client_position_id`

func scanQAQuestion(row pgx.Row) (QAQuestion, error) {
	var q QAQuestion
	var posNum *float64
	var posName *string
	err := row.Scan(
		&q.ID, &q.TenderNumber, &q.Seq, &q.Direction, &q.Status, &q.CurrentVersion,
		&q.AuthorID, &q.AuthorName, &q.ResponsibleID, &q.ResponsibleName,
		&q.Text, &q.Section, &q.DocCipher, &q.DocSheet, &q.Basis, &q.DocLink, &q.ExternalNote, &q.InternalNote,
		&q.ParentQuestionID, &q.ClientPositionID, &posNum, &posName,
		&q.DecisionText, &q.DecisionBy, &q.DecisionByName, &q.DecisionAt, &q.Acknowledged,
		&q.AccountedInCalc, &q.AccountedAt, &q.AccountedBy, &q.AccountedNote,
		&q.ReturnReason, &q.WithdrawReason, &q.ClosedAt, &q.ClosedBy,
		&q.IsLegacy, &q.LegacyNumber, &q.LegacySheet, &q.NeedsReview,
		&q.RowVersion, &q.CreatedAt, &q.CreatedBy, &q.UpdatedAt, &q.UpdatedBy,
	)
	if err != nil {
		return q, err
	}
	if q.ClientPositionID != nil && posNum != nil && posName != nil {
		q.ClientPosition = &QAClientPosition{ID: *q.ClientPositionID, PositionNumber: *posNum, WorkName: *posName}
	}
	return q, nil
}

var qaSeqQueryRe = regexp.MustCompile(`^[вВ]?-?\s*(\d{1,9})$`)

// qaEscapeLike экранирует спецсимволы LIKE.
func qaEscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// questionItems загружает вопросы тендера по фильтру (ids != nil — по id) в
// порядке seq и обогащает last_answer, packages и attachments_count.
func questionItems(ctx context.Context, q Querier, tenderNumber string, ids []string, f QAQuestionFilter) ([]QAQuestionItem, error) {
	where := []string{"q.tender_number = $1"}
	args := []any{tenderNumber}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$$", "$"+strconv.Itoa(len(args))))
	}
	if ids != nil {
		add("q.id = ANY($$::uuid[])", ids)
	}
	if len(f.Statuses) > 0 {
		add("q.status = ANY($$::text[])", f.Statuses)
	}
	if f.Section != "" {
		add("q.section = $$", f.Section)
	}
	if f.ResponsibleID != "" {
		add("q.responsible_id = $$::uuid", f.ResponsibleID)
	}
	if f.Direction != "" {
		add("q.direction = $$", f.Direction)
	}
	if f.PackageID != "" {
		add(`EXISTS (SELECT 1 FROM public.tender_qa_package_items i
			WHERE i.question_id = q.id AND i.package_id = $$::uuid)`, f.PackageID)
	}
	if s := strings.TrimSpace(f.Query); s != "" {
		like := "%" + qaEscapeLike(s) + "%"
		args = append(args, like)
		p := "$" + strconv.Itoa(len(args))
		cond := `(cv.text ILIKE ` + p + ` OR q.section ILIKE ` + p + ` OR q.doc_cipher ILIKE ` + p +
			` OR q.doc_sheet ILIKE ` + p + ` OR q.basis ILIKE ` + p + ` OR q.decision_text ILIKE ` + p +
			` OR q.legacy_number ILIKE ` + p
		if m := qaSeqQueryRe.FindStringSubmatch(s); m != nil {
			n, _ := strconv.Atoi(m[1])
			args = append(args, n)
			cond += ` OR q.seq = $` + strconv.Itoa(len(args))
		}
		where = append(where, cond+")")
	}

	rows, err := q.Query(ctx, qaQuestionSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY q.seq", args...)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.questionItems: %w", err)
	}
	defer rows.Close()
	items := make([]QAQuestionItem, 0)
	for rows.Next() {
		qq, err := scanQAQuestion(rows)
		if err != nil {
			return nil, fmt.Errorf("tenderQA.questionItems scan: %w", err)
		}
		items = append(items, QAQuestionItem{QAQuestion: qq, Packages: []QAPackageRef{}})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tenderQA.questionItems rows: %w", err)
	}
	if len(items) == 0 {
		return items, nil
	}
	return items, enrichQAItems(ctx, q, items)
}

// enrichQAItems добавляет last_answer, packages и attachments_count.
func enrichQAItems(ctx context.Context, q Querier, items []QAQuestionItem) error {
	idx := make(map[string]int, len(items))
	ids := make([]string, 0, len(items))
	for i := range items {
		idx[items[i].ID] = i
		ids = append(ids, items[i].ID)
	}

	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (aq.question_id) aq.question_id::text, a.id::text, a.text, a.kind, aq.version_no,
		       to_char(a.answer_date, 'YYYY-MM-DD'), a.received_at, a.confirmed_at,
		       to_char(a.confirmed_at AT TIME ZONE 'Europe/Moscow', 'YYYY-MM-DD')
		FROM public.tender_qa_answer_questions aq
		JOIN public.tender_qa_answers a ON a.id = aq.answer_id
		WHERE aq.question_id = ANY($1::uuid[])
		ORDER BY aq.question_id, aq.version_no DESC`, ids)
	if err != nil {
		return fmt.Errorf("tenderQA.enrich answers: %w", err)
	}
	for rows.Next() {
		var qid string
		var la QALastAnswer
		var confirmedDate string
		if err := rows.Scan(&qid, &la.ID, &la.Text, &la.Kind, &la.VersionNo, &la.AnswerDate, &la.ReceivedAt,
			&la.ConfirmedAt, &confirmedDate); err != nil {
			rows.Close()
			return fmt.Errorf("tenderQA.enrich answers scan: %w", err)
		}
		it := &items[idx[qid]]
		it.LastAnswer = &la
		if la.AnswerDate != nil {
			it.AnswerDate = la.AnswerDate
		} else {
			it.AnswerDate = &confirmedDate
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("tenderQA.enrich answers rows: %w", err)
	}

	rows, err = q.Query(ctx, `
		SELECT i.question_id::text, p.id::text, p.number, p.status, i.form_no,
		       COALESCE(to_char(p.sent_date, 'YYYY-MM-DD'), to_char(p.sent_at AT TIME ZONE 'Europe/Moscow', 'YYYY-MM-DD'))
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		WHERE i.question_id = ANY($1::uuid[])
		ORDER BY p.number`, ids)
	if err != nil {
		return fmt.Errorf("tenderQA.enrich packages: %w", err)
	}
	for rows.Next() {
		var qid string
		var ref QAPackageRef
		if err := rows.Scan(&qid, &ref.ID, &ref.Number, &ref.Status, &ref.FormNo, &ref.SentDate); err != nil {
			rows.Close()
			return fmt.Errorf("tenderQA.enrich packages scan: %w", err)
		}
		it := &items[idx[qid]]
		it.Packages = append(it.Packages, ref)
		if ref.Status == "sent" && ref.SentDate != nil && (it.SentDate == nil || *ref.SentDate < *it.SentDate) {
			d := *ref.SentDate
			it.SentDate = &d
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("tenderQA.enrich packages rows: %w", err)
	}

	rows, err = q.Query(ctx, `
		SELECT owner_id::text, count(*)
		FROM public.tender_qa_attachments
		WHERE owner_type = 'question' AND owner_id = ANY($1::uuid[])
		GROUP BY owner_id`, ids)
	if err != nil {
		return fmt.Errorf("tenderQA.enrich attachments: %w", err)
	}
	for rows.Next() {
		var qid string
		var n int
		if err := rows.Scan(&qid, &n); err != nil {
			rows.Close()
			return fmt.Errorf("tenderQA.enrich attachments scan: %w", err)
		}
		items[idx[qid]].AttachmentsCount = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("tenderQA.enrich attachments rows: %w", err)
	}
	return nil
}

// ListQuestions — список вопросов тендера с фильтрами.
func (r *TenderQARepo) ListQuestions(ctx context.Context, tenderNumber string, f QAQuestionFilter) ([]QAQuestionItem, error) {
	return questionItems(ctx, r.pool, tenderNumber, nil, f)
}

// questionItem загружает один вопрос тендера; nil — нет такого вопроса в тендере.
func questionItem(ctx context.Context, q Querier, tenderNumber, questionID string) (*QAQuestionItem, error) {
	if !IsQAUUID(questionID) {
		return nil, nil
	}
	items, err := questionItems(ctx, q, tenderNumber, []string{questionID}, QAQuestionFilter{})
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}
