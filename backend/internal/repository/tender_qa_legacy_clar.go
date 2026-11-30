package repository

import (
	"fmt"

	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Уточнения переноса (tz_edit, СТУ/ТУ, calc_check): записи без версий и пакетов.

func (g *legacyRun) clarifications() error {
	if len(g.in.Result.Clarifications) == 0 {
		return nil
	}
	seq, err := qaNextSeq(g.ctx, g.tx, qaSeqClarifications, g.tn)
	if err != nil {
		return err
	}
	for i := range g.in.Result.Clarifications {
		c := &g.in.Result.Clarifications[i]
		cl := g.cls.Clarifications[c.Key]
		switch cl.Status {
		case QALegacyUnchanged:
			g.res.Unchanged++
		case QALegacyChanged:
			if !g.in.ApplyChanges {
				g.res.LeftForReview++
				continue
			}
			if err := g.updateClarification(c, cl.ID); err != nil {
				return err
			}
		default:
			if err := g.insertClarification(c, seq); err != nil {
				return err
			}
			seq++
		}
	}
	return nil
}

func (g *legacyRun) insertClarification(c *qaxlsx.LegacyClarification, seq int) error {
	resp := g.in.resp(c.Responsible)
	respID, respName := legacyRespFields(resp, c.Responsible)
	exec := c.ExecStatus
	if exec == "" {
		exec = qaxlsx.ExecOpen
	}
	if _, err := g.tx.Exec(g.ctx, `
		INSERT INTO public.tender_qa_clarifications
			(tender_number, seq, kind, section, appendix, original_text, proposed_text, rationale, required_text, document_ref,
			 responsible_id, responsible_name, exec_status, note, pricing_note, legend,
			 is_legacy, legacy_key, legacy_hash, legacy_sheet, legacy_number, needs_review, created_by, updated_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''),
			 NULLIF($11, '')::uuid, NULLIF($12, ''), $13, NULLIF($14, ''), NULLIF($15, ''), NULLIF($16, ''),
			 true, $17, $18, $19, NULLIF($20, ''), NULLIF($21, ''), NULLIF($22, '')::uuid, NULLIF($22, '')::uuid)`,
		g.tn, seq, c.Kind, c.Section, c.Appendix, c.OriginalText, c.ProposedText, c.Rationale, c.RequiredText, c.DocumentRef,
		respID, respName, exec, c.Note, c.PricingNote, c.Legend,
		c.Key, c.Hash, c.Sheet, c.Number, legacyReview(c.NeedsReview, resp.Review), g.userID); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy clarification %q: %w", c.Key, err)
	}
	g.res.Created.Clarifications++
	return nil
}

func (g *legacyRun) updateClarification(c *qaxlsx.LegacyClarification, id string) error {
	resp := g.in.resp(c.Responsible)
	respID, respName := legacyRespFields(resp, c.Responsible)
	if _, err := g.tx.Exec(g.ctx, `
		UPDATE public.tender_qa_clarifications SET
			kind = $2, section = $3, appendix = NULLIF($4, ''), original_text = NULLIF($5, ''), proposed_text = NULLIF($6, ''),
			rationale = NULLIF($7, ''), required_text = NULLIF($8, ''), document_ref = NULLIF($9, ''),
			responsible_id = NULLIF($10, '')::uuid, responsible_name = NULLIF($11, ''),
			exec_status = COALESCE(NULLIF($12, ''), exec_status),
			note = NULLIF($13, ''), pricing_note = NULLIF($14, ''), legend = NULLIF($15, ''),
			needs_review = NULLIF($16, ''), legacy_hash = $17,
			row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($18, '')::uuid
		WHERE id = $1::uuid`,
		id, c.Kind, c.Section, c.Appendix, c.OriginalText, c.ProposedText, c.Rationale, c.RequiredText, c.DocumentRef,
		respID, respName, c.ExecStatus, c.Note, c.PricingNote, c.Legend,
		legacyReview(c.NeedsReview, resp.Review), c.Hash, g.userID); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy update clarification %q: %w", c.Key, err)
	}
	g.res.Updated.Clarifications++
	return nil
}
