package repository

import (
	"context"
	"fmt"
)

// GetQuestionCard — карточка вопроса: версии, ответы с источниками, пакеты со
// снимками, уточнения, вложения и последние 50 записей журнала.
// nil — вопроса нет в этом тендере.
func (r *TenderQARepo) GetQuestionCard(ctx context.Context, tenderNumber, questionID string) (*QAQuestionCard, error) {
	item, err := questionItem(ctx, r.pool, tenderNumber, questionID)
	if err != nil || item == nil {
		return nil, err
	}
	card := &QAQuestionCard{
		QAQuestion:       item.QAQuestion,
		LastAnswer:       item.LastAnswer,
		SentDate:         item.SentDate,
		AnswerDate:       item.AnswerDate,
		AttachmentsCount: item.AttachmentsCount,
		Versions:         []QAQuestionVersion{},
		Answers:          []QAAnswer{},
		Packages:         []QAQuestionPackage{},
		Clarifications:   []QAQuestionClarification{},
		Attachments:      []QAAttachmentMeta{},
		Audit:            []QAAuditEntry{},
	}
	steps := []func() error{
		func() (err error) { card.Versions, err = cardVersions(ctx, r.pool, questionID); return },
		func() (err error) { card.Answers, err = cardAnswers(ctx, r.pool, tenderNumber, questionID); return },
		func() (err error) { card.Packages, err = cardPackages(ctx, r.pool, questionID); return },
		func() (err error) { card.Clarifications, err = cardClarifications(ctx, r.pool, questionID); return },
		func() (err error) {
			card.Attachments, err = qaAttachmentsOf(ctx, r.pool, tenderNumber, "question", []string{questionID})
			return
		},
		func() (err error) { card.Audit, err = cardAudit(ctx, r.pool, tenderNumber, questionID); return },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return card, nil
}

func cardVersions(ctx context.Context, q Querier, questionID string) ([]QAQuestionVersion, error) {
	rows, err := q.Query(ctx, `
		SELECT v.id::text, v.version_no, v.text, v.section, v.doc_cipher, v.doc_sheet, v.basis, v.external_note,
		       v.created_at, v.created_by::text, u.full_name
		FROM public.tender_qa_question_versions v
		LEFT JOIN public.users u ON u.id = v.created_by
		WHERE v.question_id = $1::uuid
		ORDER BY v.version_no`, questionID)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card versions: %w", err)
	}
	defer rows.Close()
	out := []QAQuestionVersion{}
	for rows.Next() {
		var v QAQuestionVersion
		if err := rows.Scan(&v.ID, &v.VersionNo, &v.Text, &v.Section, &v.DocCipher, &v.DocSheet, &v.Basis,
			&v.ExternalNote, &v.CreatedAt, &v.CreatedBy, &v.CreatedByName); err != nil {
			return nil, fmt.Errorf("tenderQA.card versions scan: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func cardAnswers(ctx context.Context, q Querier, tenderNumber, questionID string) ([]QAAnswer, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id::text, a.text, a.kind, aq.version_no, aq.supersedes_answer_id::text,
		       to_char(a.answer_date, 'YYYY-MM-DD'), a.received_at, a.confirmed_at, a.confirmed_by::text, u.full_name,
		       a.package_id::text
		FROM public.tender_qa_answer_questions aq
		JOIN public.tender_qa_answers a ON a.id = aq.answer_id
		LEFT JOIN public.users u ON u.id = a.confirmed_by
		WHERE aq.question_id = $1::uuid
		ORDER BY aq.version_no`, questionID)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card answers: %w", err)
	}
	out := []QAAnswer{}
	ids := []string{}
	for rows.Next() {
		var a QAAnswer
		if err := rows.Scan(&a.ID, &a.Text, &a.Kind, &a.VersionNo, &a.SupersedesAnswer, &a.AnswerDate, &a.ReceivedAt,
			&a.ConfirmedAt, &a.ConfirmedBy, &a.ConfirmedByName, &a.PackageID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.card answers scan: %w", err)
		}
		a.Sources = []QAAnswerSource{}
		a.Attachments = []QAAttachmentMeta{}
		out = append(out, a)
		ids = append(ids, a.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	idx := make(map[string]int, len(out))
	for i := range out {
		idx[out[i].ID] = i
	}

	srows, err := q.Query(ctx, `
		SELECT s.answer_id::text, src.id::text, src.kind, src.file_name, src.sheet_name, s.locator,
		       src.email_from, src.email_date, src.email_link, s.fragment
		FROM public.tender_qa_answer_sources s
		JOIN public.tender_qa_sources src ON src.id = s.source_id
		WHERE s.answer_id = ANY($1::uuid[])
		ORDER BY src.created_at, s.locator`, ids)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card sources: %w", err)
	}
	for srows.Next() {
		var aid string
		var s QAAnswerSource
		if err := srows.Scan(&aid, &s.SourceID, &s.Kind, &s.FileName, &s.Sheet, &s.Locator,
			&s.EmailFrom, &s.EmailDate, &s.EmailLink, &s.Fragment); err != nil {
			srows.Close()
			return nil, fmt.Errorf("tenderQA.card sources scan: %w", err)
		}
		a := &out[idx[aid]]
		a.Sources = append(a.Sources, s)
	}
	srows.Close()
	if err := srows.Err(); err != nil {
		return nil, err
	}

	atts, err := qaAttachmentsOf(ctx, q, tenderNumber, "answer", ids)
	if err != nil {
		return nil, err
	}
	for _, at := range atts {
		a := &out[idx[at.OwnerID]]
		a.Attachments = append(a.Attachments, at)
	}
	return out, nil
}

func cardPackages(ctx context.Context, q Querier, questionID string) ([]QAQuestionPackage, error) {
	rows, err := q.Query(ctx, `
		SELECT p.id::text, p.number, p.public_id, p.status, to_char(p.sent_date, 'YYYY-MM-DD'), p.outgoing_ref, p.formed_at,
		       i.form_no, i.external_id, v.version_no, i.active, i.text_snapshot, i.ref_snapshot, i.basis_snapshot, i.note_snapshot
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		JOIN public.tender_qa_question_versions v ON v.id = i.question_version_id
		WHERE i.question_id = $1::uuid
		ORDER BY p.number`, questionID)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card packages: %w", err)
	}
	defer rows.Close()
	out := []QAQuestionPackage{}
	for rows.Next() {
		var p QAQuestionPackage
		var it QAPackageItemSnapshot
		if err := rows.Scan(&p.ID, &p.Number, &p.PublicID, &p.Status, &p.SentDate, &p.OutgoingRef, &p.FormedAt,
			&it.FormNo, &it.ExternalID, &it.VersionNo, &it.Active, &it.TextSnapshot, &it.RefSnapshot,
			&it.BasisSnapshot, &it.NoteSnapshot); err != nil {
			return nil, fmt.Errorf("tenderQA.card packages scan: %w", err)
		}
		p.Items = []QAPackageItemSnapshot{it}
		out = append(out, p)
	}
	return out, rows.Err()
}

func cardClarifications(ctx context.Context, q Querier, questionID string) ([]QAQuestionClarification, error) {
	rows, err := q.Query(ctx, `
		SELECT c.id::text, c.seq, c.kind, c.section, c.appendix, c.clause, c.exec_status, l.answer_id::text
		FROM public.tender_qa_clarification_links l
		JOIN public.tender_qa_clarifications c ON c.id = l.clarification_id
		WHERE l.question_id = $1::uuid
		ORDER BY c.seq`, questionID)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card clarifications: %w", err)
	}
	defer rows.Close()
	out := []QAQuestionClarification{}
	for rows.Next() {
		var c QAQuestionClarification
		if err := rows.Scan(&c.ID, &c.Seq, &c.Kind, &c.Section, &c.Appendix, &c.Clause, &c.ExecStatus, &c.AnswerID); err != nil {
			return nil, fmt.Errorf("tenderQA.card clarifications scan: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func cardAudit(ctx context.Context, q Querier, tenderNumber, questionID string) ([]QAAuditEntry, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, a.action, a.user_id::text, u.full_name, a.at, a.details
		FROM public.tender_qa_audit a
		LEFT JOIN public.users u ON u.id = a.user_id
		WHERE a.tender_number = $1 AND a.entity_type = 'question' AND a.entity_id = $2::uuid
		ORDER BY a.at DESC, a.id DESC
		LIMIT 50`, tenderNumber, questionID)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.card audit: %w", err)
	}
	defer rows.Close()
	out := []QAAuditEntry{}
	for rows.Next() {
		var e QAAuditEntry
		if err := rows.Scan(&e.ID, &e.Action, &e.UserID, &e.UserName, &e.At, &e.Details); err != nil {
			return nil, fmt.Errorf("tenderQA.card audit scan: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
