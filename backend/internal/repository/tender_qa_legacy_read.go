package repository

import (
	"context"
	"fmt"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Сверка разобранной выгрузки с БД по (tender_number, legacy_key): new / unchanged / changed.

// LegacyClassify — только чтение: ничего не пишет.
func (r *TenderQARepo) LegacyClassify(ctx context.Context, tenderNumber string, res *qaxlsx.LegacyResult,
	resp map[string]QALegacyResp) (*QALegacyClassification, error) {
	return legacyClassify(ctx, r.pool, tenderNumber, res, resp)
}

func legacyClassify(ctx context.Context, q Querier, tenderNumber string, res *qaxlsx.LegacyResult,
	resp map[string]QALegacyResp) (*QALegacyClassification, error) {
	out := &QALegacyClassification{Questions: map[string]QALegacyClass{}, Clarifications: map[string]QALegacyClass{}}
	if err := legacyClassifyQuestions(ctx, q, tenderNumber, res, resp, out); err != nil {
		return nil, err
	}
	if err := legacyClassifyClarifications(ctx, q, tenderNumber, res, resp, out); err != nil {
		return nil, err
	}
	return out, nil
}

type legacyKnownQuestion struct {
	ID, Hash, Text, Section, Basis, Decision, RespID, RespName, Answer string
}

func legacyClassifyQuestions(ctx context.Context, q Querier, tn string, res *qaxlsx.LegacyResult,
	resp map[string]QALegacyResp, out *QALegacyClassification) error {
	keys := make([]string, 0, len(res.Questions))
	for _, it := range res.Questions {
		keys = append(keys, it.Key)
	}
	known := map[string]legacyKnownQuestion{}
	if len(keys) > 0 {
		rows, err := q.Query(ctx, `
			SELECT q.legacy_key, q.id::text, COALESCE(q.legacy_hash, ''), v.text, COALESCE(q.section, ''), COALESCE(q.basis, ''),
			       COALESCE(q.decision_text, ''), COALESCE(q.responsible_id::text, ''), COALESCE(q.responsible_name, ''),
			       COALESCE((SELECT a.text FROM public.tender_qa_answer_questions aq
			                 JOIN public.tender_qa_answers a ON a.id = aq.answer_id
			                 WHERE aq.question_id = q.id ORDER BY aq.version_no DESC LIMIT 1), '')
			FROM public.tender_qa_questions q
			JOIN public.tender_qa_question_versions v ON v.question_id = q.id AND v.version_no = 1
			WHERE q.tender_number = $1 AND q.legacy_key = ANY($2::text[])`, tn, keys)
		if err != nil {
			return fmt.Errorf("tenderQA.legacyClassify questions: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			var k legacyKnownQuestion
			if err := rows.Scan(&key, &k.ID, &k.Hash, &k.Text, &k.Section, &k.Basis, &k.Decision, &k.RespID, &k.RespName, &k.Answer); err != nil {
				return fmt.Errorf("tenderQA.legacyClassify questions scan: %w", err)
			}
			known[key] = k
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for _, it := range res.Questions {
		k, ok := known[it.Key]
		switch {
		case !ok:
			out.Questions[it.Key] = QALegacyClass{Status: QALegacyNew}
		case k.Hash == it.Hash:
			out.Questions[it.Key] = QALegacyClass{Status: QALegacyUnchanged, ID: k.ID}
		default:
			var d legacyDiff
			d.cmp("вопрос", k.Text, it.Text)
			if it.Answer != "" || k.Answer != "" {
				if qamatch.TextHash(it.Answer) != qamatch.TextHash(k.Answer) {
					d = append(d, "ответ")
				}
			}
			d.cmp("решение", k.Decision, it.Decision)
			d.cmp("раздел", k.Section, it.Ref)
			d.cmp("основание", k.Basis, it.Basis)
			rid, rname := legacyRespFields(legacyResp(resp, it.Responsible), it.Responsible)
			if rid != k.RespID || rname != k.RespName {
				d = append(d, "ответственный")
			}
			out.Questions[it.Key] = QALegacyClass{Status: QALegacyChanged, What: d.String(), ID: k.ID}
		}
	}
	return nil
}

type legacyKnownClar struct {
	ID, Hash, Kind, Section, Appendix, Original, Proposed, Rationale, Required, DocRef, Note, Pricing, Legend, Exec, RespID, RespName string
}

func legacyClassifyClarifications(ctx context.Context, q Querier, tn string, res *qaxlsx.LegacyResult,
	resp map[string]QALegacyResp, out *QALegacyClassification) error {
	keys := make([]string, 0, len(res.Clarifications))
	for _, it := range res.Clarifications {
		keys = append(keys, it.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `
		SELECT legacy_key, id::text, COALESCE(legacy_hash, ''), kind, section, COALESCE(appendix, ''), COALESCE(original_text, ''),
		       COALESCE(proposed_text, ''), COALESCE(rationale, ''), COALESCE(required_text, ''), COALESCE(document_ref, ''),
		       COALESCE(note, ''), COALESCE(pricing_note, ''), COALESCE(legend, ''), exec_status,
		       COALESCE(responsible_id::text, ''), COALESCE(responsible_name, '')
		FROM public.tender_qa_clarifications
		WHERE tender_number = $1 AND legacy_key = ANY($2::text[])`, tn, keys)
	if err != nil {
		return fmt.Errorf("tenderQA.legacyClassify clarifications: %w", err)
	}
	defer rows.Close()
	known := map[string]legacyKnownClar{}
	for rows.Next() {
		var key string
		var k legacyKnownClar
		if err := rows.Scan(&key, &k.ID, &k.Hash, &k.Kind, &k.Section, &k.Appendix, &k.Original, &k.Proposed, &k.Rationale,
			&k.Required, &k.DocRef, &k.Note, &k.Pricing, &k.Legend, &k.Exec, &k.RespID, &k.RespName); err != nil {
			return fmt.Errorf("tenderQA.legacyClassify clarifications scan: %w", err)
		}
		known[key] = k
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range res.Clarifications {
		k, ok := known[it.Key]
		switch {
		case !ok:
			out.Clarifications[it.Key] = QALegacyClass{Status: QALegacyNew}
		case k.Hash == it.Hash:
			out.Clarifications[it.Key] = QALegacyClass{Status: QALegacyUnchanged, ID: k.ID}
		default:
			var d legacyDiff
			d.cmp("приложение, пункт", k.Appendix, it.Appendix)
			d.cmp("по ТЗ", k.Original, it.OriginalText)
			d.cmp("редакция СУ-10", k.Proposed, it.ProposedText)
			d.cmp("обоснование", k.Rationale, it.Rationale)
			d.cmp("что учесть", k.Required, it.RequiredText)
			d.cmp("документ", k.DocRef, it.DocumentRef)
			d.cmp("комментарий", k.Note, it.Note)
			d.cmp("ценообразование", k.Pricing, it.PricingNote)
			d.cmp("обозначения", k.Legend, it.Legend)
			d.cmp("раздел", k.Section, it.Section)
			if it.ExecStatus != "" && it.ExecStatus != k.Exec {
				d = append(d, "статус выполнения")
			}
			rid, rname := legacyRespFields(legacyResp(resp, it.Responsible), it.Responsible)
			if rid != k.RespID || rname != k.RespName {
				d = append(d, "ответственный")
			}
			out.Clarifications[it.Key] = QALegacyClass{Status: QALegacyChanged, What: d.String(), ID: k.ID}
		}
	}
	return nil
}
