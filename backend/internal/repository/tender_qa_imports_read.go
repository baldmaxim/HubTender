package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// Чтение источников ответов и строк предпросмотра. file_content наружу не выбирается.

// Строка требует решения: ждёт или отложена (пустые ответы решения не требуют).
const qaRowOpenCond = `r.decision IN ('pending', 'deferred') AND COALESCE(r.match_result, '') <> 'empty'`

// qaRowOrder — порядок строк: лист, затем номер строки по числу (R100 после R12), «frag:N» по N.
const qaRowOrder = `substring(r.locator from '^(.*)[!:][A-Za-z]*\d+$'), substring(r.locator from '(\d+)$')::bigint, r.locator`

func qaSourceSelect(withText bool) string {
	text := "NULL::text"
	if withText {
		text = "s.email_text"
	}
	return `
	SELECT s.id::text, s.tender_number, s.kind, s.status, s.file_name, s.file_sha256, s.sheet_name, s.header_row, s.column_map,
	       s.package_id::text, p.number, s.email_from, s.email_subject, s.email_date, s.received_at,
	       s.email_message_id, s.email_link, ` + text + `, s.row_version, s.created_at, s.created_by::text, u.full_name,
	       (SELECT count(*) FROM public.tender_qa_import_rows r WHERE r.source_id = s.id),
	       (SELECT count(*) FROM public.tender_qa_import_rows r WHERE r.source_id = s.id AND ` + qaRowOpenCond + `),
	       (SELECT count(*) FROM public.tender_qa_import_rows r WHERE r.source_id = s.id AND r.decision = 'confirmed')
	FROM public.tender_qa_sources s
	LEFT JOIN public.tender_qa_packages p ON p.id = s.package_id
	LEFT JOIN public.users u ON u.id = s.created_by`
}

func scanQASource(row pgx.Row) (QASource, error) {
	var s QASource
	var colMap []byte
	err := row.Scan(&s.ID, &s.TenderNumber, &s.Kind, &s.Status, &s.FileName, &s.FileSHA256, &s.SheetName, &s.HeaderRow, &colMap,
		&s.PackageID, &s.PackageNumber, &s.EmailFrom, &s.EmailSubject, &s.EmailDate, &s.ReceivedAt,
		&s.EmailMessageID, &s.EmailLink, &s.EmailText, &s.RowVersion, &s.CreatedAt, &s.CreatedBy, &s.CreatedByName,
		&s.RowsTotal, &s.RowsPending, &s.RowsConfirmed)
	if len(colMap) > 0 {
		s.ColumnMap = json.RawMessage(colMap)
	}
	return s, err
}

// qaImportSource — один источник xlsx/email тендера; nil — нет такого.
func qaImportSource(ctx context.Context, q Querier, tenderNumber, sourceID string, withText bool) (*QASource, error) {
	if !IsQAUUID(sourceID) {
		return nil, nil
	}
	s, err := scanQASource(q.QueryRow(ctx,
		qaSourceSelect(withText)+` WHERE s.id = $1::uuid AND s.tender_number = $2 AND s.kind IN ('xlsx', 'email')`,
		sourceID, tenderNumber))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.source: %w", err)
	}
	return &s, nil
}

const qaImportRowSelect = `
	SELECT r.id::text, r.source_id::text, r.locator, r.raw, r.form_no, r.external_id, r.question_text, r.ref_text, r.answer_text,
	       r.package_id::text, p.number, r.proposed_question_ids::text[], r.candidates, r.match_result, r.match_reason,
	       r.decision, r.answer_kind, r.binding_confirmed, r.merge_into_answer_id::text, r.confirmed_answer_id::text, r.updated_at
	FROM public.tender_qa_import_rows r
	LEFT JOIN public.tender_qa_packages p ON p.id = r.package_id`

func scanQAImportRow(row pgx.Row) (QAImportRow, error) {
	var r QAImportRow
	var raw, cands []byte
	err := row.Scan(&r.ID, &r.SourceID, &r.Locator, &raw, &r.FormNo, &r.ExternalID, &r.QuestionText, &r.RefText, &r.AnswerText,
		&r.PackageID, &r.PackageNumber, &r.ProposedQuestionIDs, &cands, &r.MatchResult, &r.MatchReason,
		&r.Decision, &r.AnswerKind, &r.BindingConfirmed, &r.MergeIntoAnswerID, &r.ConfirmedAnswerID, &r.UpdatedAt)
	if err != nil {
		return r, err
	}
	if len(raw) > 0 {
		r.Raw = json.RawMessage(raw)
	}
	r.Candidates = []QAImportCandidate{}
	if len(cands) > 0 {
		if err := json.Unmarshal(cands, &r.Candidates); err != nil {
			return r, fmt.Errorf("candidates json: %w", err)
		}
	}
	if r.ProposedQuestionIDs == nil {
		r.ProposedQuestionIDs = []string{}
	}
	r.Images = []QAAttachmentMeta{}
	return r, nil
}

// qaImportRows загружает строки источника (rowIDs != nil — только указанные) с картинками.
func qaImportRows(ctx context.Context, q Querier, tenderNumber, sourceID string, rowIDs []string) ([]QAImportRow, error) {
	sql := qaImportRowSelect + ` WHERE r.source_id = $1::uuid`
	args := []any{sourceID}
	if rowIDs != nil {
		sql += ` AND r.id = ANY($2::uuid[])`
		args = append(args, rowIDs)
	}
	rows, err := q.Query(ctx, sql+" ORDER BY "+qaRowOrder, args...)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.importRows: %w", err)
	}
	out := []QAImportRow{}
	for rows.Next() {
		r, err := scanQAImportRow(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.importRows scan: %w", err)
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]string, len(out))
	idx := make(map[string]int, len(out))
	for i := range out {
		ids[i] = out[i].ID
		idx[out[i].ID] = i
	}
	atts, err := qaAttachmentsOf(ctx, q, tenderNumber, "import_row", ids)
	if err != nil {
		return nil, err
	}
	for _, a := range atts {
		r := &out[idx[a.OwnerID]]
		r.Images = append(r.Images, a)
	}
	return out, nil
}

// ListImports — источники ответов тендера (xlsx и письма), новые сверху; без текста письма.
func (r *TenderQARepo) ListImports(ctx context.Context, tenderNumber string) ([]QASource, error) {
	rows, err := r.pool.Query(ctx, qaSourceSelect(false)+
		` WHERE s.tender_number = $1 AND s.kind IN ('xlsx', 'email') ORDER BY s.created_at DESC, s.id`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.ListImports: %w", err)
	}
	defer rows.Close()
	out := []QASource{}
	for rows.Next() {
		s, err := scanQASource(rows)
		if err != nil {
			return nil, fmt.Errorf("tenderQA.ListImports scan: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetImport — источник со строками; nil — нет такого источника в тендере.
func (r *TenderQARepo) GetImport(ctx context.Context, tenderNumber, sourceID string) (*QAImportDetail, error) {
	return getImportDetail(ctx, r.pool, tenderNumber, sourceID)
}

func getImportDetail(ctx context.Context, q Querier, tenderNumber, sourceID string) (*QAImportDetail, error) {
	src, err := qaImportSource(ctx, q, tenderNumber, sourceID, true)
	if err != nil || src == nil {
		return nil, err
	}
	rows, err := qaImportRows(ctx, q, tenderNumber, sourceID, nil)
	if err != nil {
		return nil, err
	}
	return &QAImportDetail{Source: *src, Rows: rows}, nil
}

// SourceState возвращает источник с байтами файла/текстом письма для разбора; nil — нет такого.
func (r *TenderQARepo) SourceState(ctx context.Context, tenderNumber, sourceID string) (*QASourceState, error) {
	if !IsQAUUID(sourceID) {
		return nil, nil
	}
	var st QASourceState
	var name, text, pkg, key *string
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, kind, status, file_name, file_content, email_text, package_id::text, storage_key
		FROM public.tender_qa_sources
		WHERE id = $1::uuid AND tender_number = $2 AND kind IN ('xlsx', 'email')`, sourceID, tenderNumber,
	).Scan(&st.ID, &st.Kind, &st.Status, &name, &st.FileContent, &text, &pkg, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.SourceState: %w", err)
	}
	if st.FileContent == nil && key != nil {
		data, err := r.files.ReadAll(ctx, *key)
		if err != nil {
			return nil, fmt.Errorf("tenderQA.SourceState storage: %w", err)
		}
		st.FileContent = data
	}
	if name != nil {
		st.FileName = *name
	}
	if text != nil {
		st.EmailText = *text
	}
	if pkg != nil {
		st.PackageID = *pkg
	}
	return &st, nil
}

// PackageByPublicID — пакет ЭТОГО тендера по public_id (TH-P-XXXXXXXX); nil — нет (в т.ч. чужой).
func (r *TenderQARepo) PackageByPublicID(ctx context.Context, tenderNumber, publicID string) (*QAMatchPackage, error) {
	var p QAMatchPackage
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, number, public_id, status FROM public.tender_qa_packages
		WHERE tender_number = $1 AND public_id = $2`, tenderNumber, publicID,
	).Scan(&p.ID, &p.Number, &p.PublicID, &p.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.PackageByPublicID: %w", err)
	}
	return &p, nil
}

// qaMatchNoteJoin — текст вопроса в форме с пояснением (так его видит заказчик при include_notes).
func qaMatchNoteJoin(text string, note *string) string {
	if note != nil && *note != "" {
		return text + "\nПояснение: " + *note
	}
	return text
}

// loadMatchContext собирает данные ТОЛЬКО этого тендера для qamatch.Match:
// строки неотменённых пакетов, вопросы (кроме снятых) и последний подтверждённый ответ каждого вопроса.
func loadMatchContext(ctx context.Context, q Querier, tenderNumber string) (*QAMatchContext, error) {
	mc := &QAMatchContext{}

	prows, err := q.Query(ctx, `SELECT id::text, number, public_id, status FROM public.tender_qa_packages
		WHERE tender_number = $1 ORDER BY number`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.matchContext packages: %w", err)
	}
	for prows.Next() {
		var p QAMatchPackage
		if err := prows.Scan(&p.ID, &p.Number, &p.PublicID, &p.Status); err != nil {
			prows.Close()
			return nil, fmt.Errorf("tenderQA.matchContext packages scan: %w", err)
		}
		mc.Packages = append(mc.Packages, p)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return nil, err
	}

	irows, err := q.Query(ctx, `
		SELECT i.id::text, p.id::text, p.number, i.form_no, i.external_id, i.question_id::text, i.text_snapshot, i.note_snapshot
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_packages p ON p.id = i.package_id
		WHERE p.tender_number = $1 AND p.status <> 'cancelled'
		ORDER BY p.number, i.form_no`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.matchContext items: %w", err)
	}
	for irows.Next() {
		var it qamatch.PackageItem
		var note *string
		if err := irows.Scan(&it.ItemID, &it.PackageID, &it.PackageNumber, &it.FormNo, &it.ExternalID, &it.QuestionID,
			&it.TextSnapshot, &note); err != nil {
			irows.Close()
			return nil, fmt.Errorf("tenderQA.matchContext items scan: %w", err)
		}
		it.TextSnapshot = qaMatchNoteJoin(it.TextSnapshot, note)
		mc.Items = append(mc.Items, it)
	}
	irows.Close()
	if err := irows.Err(); err != nil {
		return nil, err
	}

	qrows, err := q.Query(ctx, `
		SELECT q.id::text, q.seq, v.text,
		       concat_ws(', ', NULLIF(btrim(v.section), ''), NULLIF(btrim(v.doc_cipher), ''), NULLIF(btrim(v.doc_sheet), '')),
		       q.direction, q.status
		FROM public.tender_qa_questions q
		JOIN public.tender_qa_question_versions v ON v.question_id = q.id AND v.version_no = q.current_version
		WHERE q.tender_number = $1 AND q.status <> 'withdrawn'
		ORDER BY q.seq`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.matchContext questions: %w", err)
	}
	for qrows.Next() {
		var qq qamatch.Question
		if err := qrows.Scan(&qq.ID, &qq.Seq, &qq.Text, &qq.Ref, &qq.Direction, &qq.Status); err != nil {
			qrows.Close()
			return nil, fmt.Errorf("tenderQA.matchContext questions scan: %w", err)
		}
		mc.Questions = append(mc.Questions, qq)
	}
	qrows.Close()
	if err := qrows.Err(); err != nil {
		return nil, err
	}

	arows, err := q.Query(ctx, `
		SELECT DISTINCT ON (aq.question_id) aq.question_id::text, a.text_hash
		FROM public.tender_qa_answer_questions aq
		JOIN public.tender_qa_answers a ON a.id = aq.answer_id
		WHERE a.tender_number = $1
		ORDER BY aq.question_id, aq.version_no DESC`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.matchContext answers: %w", err)
	}
	defer arows.Close()
	for arows.Next() {
		var a qamatch.ConfirmedAnswer
		if err := arows.Scan(&a.QuestionID, &a.TextHash); err != nil {
			return nil, fmt.Errorf("tenderQA.matchContext answers scan: %w", err)
		}
		mc.Answers = append(mc.Answers, a)
	}
	return mc, arows.Err()
}

// GetSource — источник без строк; nil — нет такого источника в тендере.
func (r *TenderQARepo) GetSource(ctx context.Context, tenderNumber, sourceID string) (*QASource, error) {
	return qaImportSource(ctx, r.pool, tenderNumber, sourceID, true)
}

// PackageByID — пакет ЭТОГО тендера по id; nil — нет (в т.ч. чужой).
func (r *TenderQARepo) PackageByID(ctx context.Context, tenderNumber, packageID string) (*QAMatchPackage, error) {
	if !IsQAUUID(packageID) {
		return nil, nil
	}
	var p QAMatchPackage
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, number, public_id, status FROM public.tender_qa_packages
		WHERE tender_number = $1 AND id = $2::uuid`, tenderNumber, packageID,
	).Scan(&p.ID, &p.Number, &p.PublicID, &p.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.PackageByID: %w", err)
	}
	return &p, nil
}
