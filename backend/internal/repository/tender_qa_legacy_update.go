package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/storage"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Применение изменений из таблицы (apply_changes) и вложения-картинки.

// updateQuestion обновляет вопрос по изменённой записи таблицы.
// Вопрос из пакета, сформированного в системе, не трогается — причина идёт в skipped_items.
func (g *legacyRun) updateQuestion(q *qaxlsx.LegacyQuestion, qid string) error {
	var pkgNo int
	err := g.tx.QueryRow(g.ctx, `
		SELECT p.number FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		WHERE i.question_id = $1::uuid AND NOT p.is_legacy AND p.status <> 'cancelled'
		ORDER BY p.number LIMIT 1`, qid).Scan(&pkgNo)
	if err == nil {
		g.res.LeftForReview++
		g.res.SkippedItems = append(g.res.SkippedItems, QALegacySkippedItem{
			Key: q.Key, Reason: fmt.Sprintf("Вопрос входит в пакет №%d, сформированный в системе, — правка из таблицы не применена", pkgNo)})
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("tenderQA.ApplyLegacy package check %q: %w", q.Key, err)
	}

	resp := g.in.resp(q.Responsible)
	respID, respName := legacyRespFields(resp, q.Responsible)
	hasDecision := q.Decision != "" || q.Acknowledged
	if _, err := g.tx.Exec(g.ctx, `
		UPDATE public.tender_qa_questions SET
			responsible_id = NULLIF($2, '')::uuid, responsible_name = NULLIF($3, ''),
			section = NULLIF($4, ''), basis = NULLIF($5, ''), decision_text = NULLIF($6, ''), acknowledged = $7,
			decision_by = CASE WHEN $8 THEN COALESCE(decision_by, NULLIF($12, '')::uuid) ELSE decision_by END,
			decision_at = CASE WHEN $8 THEN COALESCE(decision_at, now()) ELSE decision_at END,
			needs_review = NULLIF($9, ''), legacy_hash = $10,
			created_at = COALESCE((NULLIF($11, '')::date + interval '12 hours') AT TIME ZONE 'Europe/Moscow', created_at),
			row_version = row_version + 1, updated_at = now(), updated_by = NULLIF($12, '')::uuid
		WHERE id = $1::uuid`,
		qid, respID, respName, q.Ref, q.Basis, q.Decision, q.Acknowledged, hasDecision,
		legacyReview(q.NeedsReview, resp.Review), q.Hash, legacyDate(q.Date), g.userID); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy update %q: %w", q.Key, err)
	}
	var vid string
	if err := g.tx.QueryRow(g.ctx, `
		UPDATE public.tender_qa_question_versions SET text = $2, section = NULLIF($3, ''), basis = NULLIF($4, '')
		WHERE question_id = $1::uuid AND version_no = 1 RETURNING id::text`, qid, q.Text, q.Ref, q.Basis).Scan(&vid); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy update version %q: %w", q.Key, err)
	}
	if _, err := g.tx.Exec(g.ctx, `
		UPDATE public.tender_qa_package_items
		SET text_snapshot = $2, ref_snapshot = NULLIF($3, ''), basis_snapshot = NULLIF($4, '')
		WHERE question_version_id = $1::uuid`, vid, q.Text, q.Ref, q.Basis); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy update items %q: %w", q.Key, err)
	}
	g.res.Updated.Questions++

	answerID, err := g.updateAnswer(q, qid)
	if err != nil {
		return err
	}
	n, err := g.addImages("question", qid, q.Sheet, q.QuestionImages, true)
	if err != nil {
		return err
	}
	g.res.Updated.Attachments += n
	if answerID != "" {
		n, err := g.addImages("answer", answerID, q.Sheet, q.AnswerImages, false)
		if err != nil {
			return err
		}
		g.res.Updated.Attachments += n
	}
	return nil
}

// updateAnswer: новая версия ответа, если текст отличается от последнего; возвращает ответ, к которому
// относятся картинки ответа ("" — ответа нет).
func (g *legacyRun) updateAnswer(q *qaxlsx.LegacyQuestion, qid string) (string, error) {
	var prevID, prevHash string
	var prevNo int
	err := g.tx.QueryRow(g.ctx, `
		SELECT a.id::text, a.text_hash, aq.version_no FROM public.tender_qa_answer_questions aq
		JOIN public.tender_qa_answers a ON a.id = aq.answer_id
		WHERE aq.question_id = $1::uuid ORDER BY aq.version_no DESC LIMIT 1`, qid).Scan(&prevID, &prevHash, &prevNo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("tenderQA.ApplyLegacy latest answer %q: %w", q.Key, err)
	}
	if q.Answer == "" {
		return prevID, nil // ответ из таблицы убран — существующий ответ не удаляем
	}
	if prevID != "" && prevHash == qamatch.TextHash(q.Answer) {
		return prevID, nil
	}
	if err := g.addAnswer(qid, q, prevNo+1, prevID); err != nil {
		return "", err
	}
	g.res.Updated.Answers++
	if _, err := g.tx.Exec(g.ctx, `
		UPDATE public.tender_qa_questions SET status = 'answered', row_version = row_version + 1, updated_at = now()
		WHERE id = $1::uuid AND status IN ('draft', 'review', 'ready', 'sent', 'partial')`, qid); err != nil {
		return "", fmt.Errorf("tenderQA.ApplyLegacy answered status %q: %w", q.Key, err)
	}
	return g.answerOf[qid], nil
}

// addImages сохраняет картинки листа вложениями владельца; одинаковые по sha256 не дублируются.
func (g *legacyRun) addImages(ownerType, ownerID, sheet string, imgs []qaxlsx.RowImage, external bool) (int, error) {
	return legacyAddImages(g.ctx, g.tx, qaFilesFor(g.tx), g.tn, g.userID, ownerType, ownerID, sheet, imgs, external)
}

func legacyAddImages(ctx context.Context, q Querier, ft *qaFileTx, tn, userID, ownerType, ownerID, sheet string, imgs []qaxlsx.RowImage, external bool) (int, error) {
	if ownerID == "" {
		return 0, nil
	}
	added := 0
	for _, img := range imgs {
		sum := sha256.Sum256(img.Data)
		sha := hex.EncodeToString(sum[:])
		var exists bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tender_qa_attachments
			WHERE owner_type = $1 AND owner_id = $2::uuid AND sha256 = $3)`, ownerType, ownerID, sha).Scan(&exists); err != nil {
			return added, fmt.Errorf("tenderQA.ApplyLegacy image exists: %w", err)
		}
		if exists {
			continue
		}
		mime := qaxlsx.MimeByExt(img.Ext)
		content, key, err := ft.store(ctx, storage.AreaQAAttachments, tn, img.Name, mime, img.Data)
		if err != nil {
			return added, err
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO public.tender_qa_attachments
				(tender_number, owner_type, owner_id, file_name, mime, size_bytes, sha256, content, storage_key, is_external, origin, created_by)
			VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::uuid)`,
			tn, ownerType, ownerID, img.Name, mime, len(img.Data), sha, content, key, external,
			"xlsx:"+sheet+"!"+img.Cell, userID); err != nil {
			return added, fmt.Errorf("tenderQA.ApplyLegacy image insert: %w", err)
		}
		added++
	}
	return added, nil
}
