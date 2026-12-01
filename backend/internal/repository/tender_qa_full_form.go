package repository

import (
	"context"
	"fmt"
)

// FullFormData собирает данные полной формы для заказчика: все исходящие вопросы тендера, кроме снятых,
// по порядку seq; у каждого — текущая версия, текущий (последний по version_no) ответ, принятое решение и все
// вложения вопроса (независимо от is_external). Только чтение: без транзакции, блокировок и записи в журнал.
func (r *TenderQARepo) FullFormData(ctx context.Context, tenderNumber string) (*QAFullFormData, error) {
	data := &QAFullFormData{TenderNumber: tenderNumber, Questions: []QAFullFormQuestion{}}
	if err := r.pool.QueryRow(ctx, `SELECT now()`).Scan(&data.BuiltAt); err != nil {
		return nil, fmt.Errorf("tenderQA.FullFormData now: %w", err)
	}
	req, err := loadRequisites(ctx, r.pool, tenderNumber)
	if err != nil {
		return nil, err
	}
	data.Requisites = req

	rows, err := r.pool.Query(ctx, `
		SELECT q.id::text, q.seq, v.id::text, v.version_no, v.text,
		       COALESCE(v.section, ''), COALESCE(v.doc_cipher, ''), COALESCE(v.doc_sheet, ''),
		       COALESCE(v.basis, ''), COALESCE(v.external_note, ''),
		       COALESCE(a.text, ''), COALESCE(q.decision_text, ''), pi.sent_on
		FROM public.tender_qa_questions q
		JOIN public.tender_qa_question_versions v ON v.question_id = q.id AND v.version_no = q.current_version
		LEFT JOIN LATERAL (
			SELECT a2.text FROM public.tender_qa_answer_questions aq
			JOIN public.tender_qa_answers a2 ON a2.id = aq.answer_id
			WHERE aq.question_id = q.id ORDER BY aq.version_no DESC LIMIT 1
		) a ON true
		LEFT JOIN LATERAL (
			SELECT COALESCE(p.sent_date, (p.sent_at AT TIME ZONE 'Europe/Moscow')::date) AS sent_on
			FROM public.tender_qa_package_items i
			JOIN public.tender_qa_packages p ON p.id = i.package_id
			WHERE i.active AND i.question_version_id = v.id
			ORDER BY (p.sent_date IS NOT NULL OR p.sent_at IS NOT NULL) DESC, p.number DESC LIMIT 1
		) pi ON true
		WHERE q.tender_number = $1 AND q.direction = $2 AND q.status <> $3
		ORDER BY q.seq`, tenderNumber, QADirectionOutgoing, QAStatusWithdrawn)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.FullFormData questions: %w", err)
	}
	ids := []string{}
	for rows.Next() {
		var fq QAFullFormQuestion
		if err := rows.Scan(&fq.QuestionID, &fq.Seq, &fq.VersionID, &fq.VersionNo, &fq.Text,
			&fq.Section, &fq.DocCipher, &fq.DocSheet, &fq.Basis, &fq.ExternalNote, &fq.Answer, &fq.Decision, &fq.SentOn); err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.FullFormData scan: %w", err)
		}
		fq.FormNo = fq.Seq
		data.Questions = append(data.Questions, fq)
		ids = append(ids, fq.QuestionID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return data, nil
	}
	atts, err := qaFormAttachments(ctx, r.pool, r.files, tenderNumber, ids, false)
	if err != nil {
		return nil, err
	}
	for i := range data.Questions {
		data.Questions[i].Attachments = atts[data.Questions[i].QuestionID]
	}
	return data, nil
}
