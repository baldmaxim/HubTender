package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/storage"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Запись переноса Google Sheets (§8): одна транзакция под advisory-блокировкой тендера.

// legacyRun — состояние одной записи.
type legacyRun struct {
	ctx      context.Context
	tx       pgx.Tx
	tn       string
	userID   string
	in       QALegacyApplyInput
	cls      *QALegacyClassification
	sourceID string
	res      *QALegacyApplyResult
	nextSeq  int
	groups   map[string]*legacyPkgGroup // legacy-пакеты: ключ группы → вопросы, добавленные этим прогоном
	groupOrd []string
	answerOf map[string]string // question_id → ответ, созданный этим прогоном
}

// ApplyLegacy записывает перенос. Источник один на файл (повтор файла переиспользует его).
func (r *TenderQARepo) ApplyLegacy(ctx context.Context, tenderNumber, userID string, in QALegacyApplyInput) (*QALegacyApplyResult, error) {
	run := &legacyRun{
		ctx: ctx, tn: tenderNumber, userID: userID, in: in,
		res:      &QALegacyApplyResult{SkippedSheets: []QALegacySkippedSheet{}, SkippedItems: []QALegacySkippedItem{}},
		groups:   map[string]*legacyPkgGroup{},
		answerOf: map[string]string{},
	}
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		run.tx = tx
		if err := qaLockTender(ctx, tx, tenderNumber); err != nil {
			return err
		}
		cls, err := legacyClassify(ctx, tx, tenderNumber, in.Result, in.Resp)
		if err != nil {
			return err
		}
		run.cls = cls
		if err := run.upsertSource(); err != nil {
			return err
		}
		if len(in.Result.Questions) > 0 {
			if run.nextSeq, err = qaNextSeq(ctx, tx, qaSeqQuestions, tenderNumber); err != nil {
				return err
			}
		}
		for i := range in.Result.Questions {
			if err := run.question(&in.Result.Questions[i]); err != nil {
				return err
			}
		}
		if err := run.packages(); err != nil {
			return err
		}
		if err := run.clarifications(); err != nil {
			return err
		}
		return qaAudit(ctx, tx, tenderNumber, "source", run.sourceID, "legacy.apply", userID, map[string]any{
			"file_sha256": in.FileSHA256, "apply_changes": in.ApplyChanges,
			"created": run.res.Created, "updated": run.res.Updated,
			"unchanged": run.res.Unchanged, "left_for_review": run.res.LeftForReview,
		})
	})
	if err != nil {
		return nil, err
	}
	return run.res, nil
}

// upsertSource создаёт источник переноса; повтор того же файла возвращает тот же.
func (g *legacyRun) upsertSource() error {
	var parsed any
	if len(g.in.ParsedJSON) > 0 {
		parsed = string(g.in.ParsedJSON)
	}
	ft := qaFilesFor(g.tx)
	content, key := g.in.FileData, (*string)(nil)
	if len(g.in.FileData) > 0 {
		var perr error
		if content, key, perr = ft.store(g.ctx, storage.AreaQASources, g.tn, g.in.FileName, qaXlsxMime, g.in.FileData); perr != nil {
			return perr
		}
	}
	var ownKey bool
	if err := g.tx.QueryRow(g.ctx, `
		INSERT INTO public.tender_qa_sources
			(tender_number, kind, status, file_content, storage_key, file_name, file_sha256, content_sha256, parsed, created_by)
		VALUES ($1, $2, 'confirmed', $3, $8, $4, $5, $5, $6::jsonb, NULLIF($7, '')::uuid)
		ON CONFLICT (tender_number, kind, content_sha256) DO UPDATE SET row_version = tender_qa_sources.row_version
		RETURNING id::text, storage_key IS NOT DISTINCT FROM $8::text`,
		g.tn, g.in.SourceKind, content, g.in.FileName, g.in.FileSHA256, parsed, g.userID, key).Scan(&g.sourceID, &ownKey); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy source: %w", err)
	}
	if key != nil && !ownKey {
		ft.discard(*key) // повтор файла: источник уже есть со своим объектом
	}
	g.res.SourceID = g.sourceID
	return nil
}

func legacyStatusFor(q *qaxlsx.LegacyQuestion, sentGroup bool) string {
	switch {
	case q.Answer != "":
		return QAStatusAnswered
	case sentGroup:
		return QAStatusSent
	}
	return QAStatusReview
}

// question обрабатывает одну запись вопроса по результату сверки.
func (g *legacyRun) question(q *qaxlsx.LegacyQuestion) error {
	cl := g.cls.Questions[q.Key]
	switch cl.Status {
	case QALegacyUnchanged:
		g.res.Unchanged++
		return nil
	case QALegacyChanged:
		if !g.in.ApplyChanges {
			g.res.LeftForReview++
			return nil
		}
		return g.updateQuestion(q, cl.ID)
	}
	return g.insertQuestion(q)
}

// sentGroup возвращает отправленную группу листа для записи (только для исходящих).
func (g *legacyRun) sentGroup(q *qaxlsx.LegacyQuestion) *qaxlsx.LegacyGroup {
	if g.in.Directions[q.Sheet] != qaxlsx.DirOutgoing || q.GroupIndex == 0 {
		return nil
	}
	for _, sh := range g.in.Result.Sheets {
		if sh.Name != q.Sheet {
			continue
		}
		for i := range sh.Groups {
			if sh.Groups[i].Index == q.GroupIndex && sh.Groups[i].Sent {
				return &sh.Groups[i]
			}
		}
	}
	return nil
}

func (g *legacyRun) insertQuestion(q *qaxlsx.LegacyQuestion) error {
	resp := g.in.resp(q.Responsible)
	respID, respName := legacyRespFields(resp, q.Responsible)
	group := g.sentGroup(q)
	status := legacyStatusFor(q, group != nil)
	hasDecision := q.Decision != "" || q.Acknowledged

	var qid, vid string
	err := g.tx.QueryRow(g.ctx, `
		INSERT INTO public.tender_qa_questions
			(tender_number, seq, direction, status, current_version, author_id, responsible_id, responsible_name,
			 section, basis, decision_text, decision_by, decision_at, acknowledged,
			 is_legacy, legacy_key, legacy_hash, legacy_number, legacy_sheet, needs_review,
			 created_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, 1, NULLIF($5, '')::uuid, NULLIF($6, '')::uuid, NULLIF($7, ''),
			 NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), CASE WHEN $11 THEN NULLIF($5, '')::uuid END,
			 CASE WHEN $11 THEN now() END, $12,
			 true, $13, $14, NULLIF($15, ''), $16, NULLIF($17, ''),
			 COALESCE((NULLIF($18, '')::date + interval '12 hours') AT TIME ZONE 'Europe/Moscow', now()),
			 NULLIF($5, '')::uuid, NULLIF($5, '')::uuid)
		RETURNING id::text`,
		g.tn, g.nextSeq, g.in.Directions[q.Sheet], status, g.userID, respID, respName,
		q.Ref, q.Basis, q.Decision, hasDecision, q.Acknowledged,
		q.Key, q.Hash, q.Number, q.Sheet, legacyReview(q.NeedsReview, resp.Review), legacyDate(q.Date)).Scan(&qid)
	if err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy question %q: %w", q.Key, err)
	}
	g.nextSeq++
	if err := g.tx.QueryRow(g.ctx, `
		INSERT INTO public.tender_qa_question_versions (question_id, version_no, text, section, basis, created_by)
		VALUES ($1::uuid, 1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, '')::uuid) RETURNING id::text`,
		qid, q.Text, q.Ref, q.Basis, g.userID).Scan(&vid); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy version %q: %w", q.Key, err)
	}
	g.res.Created.Questions++

	if q.Answer != "" {
		if err := g.addAnswer(qid, q, 1, ""); err != nil {
			return err
		}
		g.res.Created.Answers++
	}
	n, err := g.addImages("question", qid, q.Sheet, q.QuestionImages, true)
	if err != nil {
		return err
	}
	g.res.Created.Attachments += n
	if q.Answer != "" {
		n, err := g.addImages("answer", g.answerOf[qid], q.Sheet, q.AnswerImages, false)
		if err != nil {
			return err
		}
		g.res.Created.Attachments += n
	}
	if group != nil {
		pg := g.pkgGroup(q.Sheet, group)
		pg.items = append(pg.items, legacyPkgItem{questionID: qid, versionID: vid, q: q})
	}
	return nil
}

// addAnswer создаёт ответ версии versionNo (supersedes — прежний ответ вопроса).
func (g *legacyRun) addAnswer(questionID string, q *qaxlsx.LegacyQuestion, versionNo int, supersedes string) error {
	var aid string
	if err := g.tx.QueryRow(g.ctx, `
		INSERT INTO public.tender_qa_answers
			(tender_number, text, text_hash, kind, answer_date, received_at, confirmed_at, confirmed_by)
		VALUES ($1, $2, $3, 'full', NULLIF($4, '')::date,
			(NULLIF($4, '')::date + interval '12 hours') AT TIME ZONE 'Europe/Moscow', now(), NULLIF($5, '')::uuid)
		RETURNING id::text`,
		g.tn, q.Answer, qamatch.TextHash(q.Answer), legacyDate(q.AnswerDate), g.userID).Scan(&aid); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy answer %q: %w", q.Key, err)
	}
	if _, err := g.tx.Exec(g.ctx, `
		INSERT INTO public.tender_qa_answer_questions (answer_id, question_id, version_no, supersedes_answer_id)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, '')::uuid)`, aid, questionID, versionNo, supersedes); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy answer link %q: %w", q.Key, err)
	}
	if _, err := g.tx.Exec(g.ctx, `
		INSERT INTO public.tender_qa_answer_sources (answer_id, source_id, locator)
		VALUES ($1::uuid, $2::uuid, $3) ON CONFLICT (answer_id, source_id, locator) DO NOTHING`,
		aid, g.sourceID, legacyLocator(q.Sheet, q.Row)); err != nil {
		return fmt.Errorf("tenderQA.ApplyLegacy answer source %q: %w", q.Key, err)
	}
	g.answerOf[questionID] = aid
	return nil
}
