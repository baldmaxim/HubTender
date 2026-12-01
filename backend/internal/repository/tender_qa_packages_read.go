package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Чтение пакетов вопросов: список, карточка, кандидаты, реквизиты шапки формы.

const qaPackageSelect = `
	SELECT p.id::text, p.tender_number, p.number, p.public_id, p.status, p.is_legacy, p.template_version,
	       p.include_notes, p.include_attachments, p.file_name, p.file_sha256, (p.file_content IS NOT NULL OR p.storage_key IS NOT NULL),
	       p.formed_at, p.formed_by::text, fu.full_name, p.sent_at, p.sent_by::text, su.full_name,
	       to_char(p.sent_date, 'YYYY-MM-DD'), p.outgoing_ref,
	       p.cancelled_at, p.cancelled_by::text, cu.full_name, p.cancel_reason, p.row_version, p.created_at
	FROM public.tender_qa_packages p
	LEFT JOIN public.users fu ON fu.id = p.formed_by
	LEFT JOIN public.users su ON su.id = p.sent_by
	LEFT JOIN public.users cu ON cu.id = p.cancelled_by`

func scanQAPackage(row pgx.Row) (QAPackage, error) {
	var p QAPackage
	err := row.Scan(&p.ID, &p.TenderNumber, &p.Number, &p.PublicID, &p.Status, &p.IsLegacy, &p.TemplateVersion,
		&p.IncludeNotes, &p.IncludeAttachments, &p.FileName, &p.FileSHA256, &p.HasFile,
		&p.FormedAt, &p.FormedBy, &p.FormedByName, &p.SentAt, &p.SentBy, &p.SentByName,
		&p.SentDate, &p.OutgoingRef,
		&p.CancelledAt, &p.CancelledBy, &p.CancelledByName, &p.CancelReason, &p.RowVersion, &p.CreatedAt)
	p.Items = []QAPackageItem{}
	return p, err
}

// qaPackages загружает пакеты тендера (ids != nil — только указанные) со строками, по номеру.
func qaPackages(ctx context.Context, q Querier, tenderNumber string, ids []string) ([]QAPackage, error) {
	sql := qaPackageSelect + ` WHERE p.tender_number = $1`
	args := []any{tenderNumber}
	if ids != nil {
		sql += ` AND p.id = ANY($2::uuid[])`
		args = append(args, ids)
	}
	rows, err := q.Query(ctx, sql+` ORDER BY p.number`, args...)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.packages: %w", err)
	}
	out := []QAPackage{}
	for rows.Next() {
		p, err := scanQAPackage(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.packages scan: %w", err)
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	idx := make(map[string]int, len(out))
	pids := make([]string, len(out))
	for i := range out {
		idx[out[i].ID] = i
		pids[i] = out[i].ID
	}
	irows, err := q.Query(ctx, `
		SELECT i.package_id::text, i.question_id::text, qq.seq, qq.status, i.form_no, i.external_id, v.version_no, i.active,
		       i.text_snapshot, i.ref_snapshot, i.basis_snapshot, i.note_snapshot
		FROM public.tender_qa_package_items i
		JOIN public.tender_qa_questions qq ON qq.id = i.question_id
		JOIN public.tender_qa_question_versions v ON v.id = i.question_version_id
		WHERE i.package_id = ANY($1::uuid[])
		ORDER BY i.package_id, i.form_no`, pids)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.packages items: %w", err)
	}
	defer irows.Close()
	for irows.Next() {
		var pid string
		var it QAPackageItem
		if err := irows.Scan(&pid, &it.QuestionID, &it.QuestionSeq, &it.QuestionStatus, &it.FormNo, &it.ExternalID,
			&it.VersionNo, &it.Active, &it.TextSnapshot, &it.RefSnapshot, &it.BasisSnapshot, &it.NoteSnapshot); err != nil {
			return nil, fmt.Errorf("tenderQA.packages items scan: %w", err)
		}
		p := &out[idx[pid]]
		p.Items = append(p.Items, it)
	}
	if err := irows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].ItemsCount = len(out[i].Items)
	}
	return out, nil
}

// qaPackage — один пакет тендера; nil — нет такого пакета в этом тендере.
func qaPackage(ctx context.Context, q Querier, tenderNumber, packageID string) (*QAPackage, error) {
	if !IsQAUUID(packageID) {
		return nil, nil
	}
	list, err := qaPackages(ctx, q, tenderNumber, []string{packageID})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// ListPackages — пакеты тендера по номеру (с отменёнными).
func (r *TenderQARepo) ListPackages(ctx context.Context, tenderNumber string) ([]QAPackage, error) {
	return qaPackages(ctx, r.pool, tenderNumber, nil)
}

// GetPackage — пакет со строками; nil — нет в этом тендере.
func (r *TenderQARepo) GetPackage(ctx context.Context, tenderNumber, packageID string) (*QAPackage, error) {
	return qaPackage(ctx, r.pool, tenderNumber, packageID)
}

// PackageCandidates — не отправленные исходящие вопросы (QAUnsentStatuses), текущая версия которых не в живом пакете.
func (r *TenderQARepo) PackageCandidates(ctx context.Context, tenderNumber string) ([]QAQuestionItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT q.id::text FROM public.tender_qa_questions q
		WHERE q.tender_number = $1 AND q.direction = 'outgoing' AND q.status = ANY($2::text[])
		  AND NOT EXISTS (
		      SELECT 1 FROM public.tender_qa_package_items i
		      JOIN public.tender_qa_question_versions v ON v.id = i.question_version_id
		      WHERE i.question_id = q.id AND i.active AND v.version_no = q.current_version)
		ORDER BY q.seq`, tenderNumber, QAUnsentStatuses)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.PackageCandidates: %w", err)
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("tenderQA.PackageCandidates scan: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return questionItems(ctx, r.pool, tenderNumber, ids, QAQuestionFilter{})
}

// loadRequisites — реквизиты как у qa-anchor: перечень, иначе последняя версия расчёта.
// В перечне может быть несколько строк с одним номером: берём неархивную свежую.
func loadRequisites(ctx context.Context, q Querier, tenderNumber string) (QARequisites, error) {
	var title, client, address *string
	err := q.QueryRow(ctx, `
		SELECT title, client_name, object_address FROM public.tender_registry
		WHERE btrim(tender_number) = $1
		ORDER BY is_archived, created_at DESC NULLS LAST, id
		LIMIT 1`, tenderNumber).Scan(&title, &client, &address)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return QARequisites{}, fmt.Errorf("tenderQA.requisites registry: %w", err)
	}
	req := QARequisites{}
	if title != nil {
		req.Title = *title
	}
	if client != nil {
		req.ClientName = *client
	}
	if address != nil {
		req.ObjectAddress = *address
	}
	if req.Title != "" && req.ClientName != "" {
		return req, nil
	}
	var calcTitle, calcClient *string
	err = q.QueryRow(ctx, `
		SELECT title, client_name FROM public.tenders
		WHERE btrim(tender_number) = $1
		ORDER BY COALESCE(version, 0) DESC, created_at DESC NULLS LAST, id
		LIMIT 1`, tenderNumber).Scan(&calcTitle, &calcClient)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return QARequisites{}, fmt.Errorf("tenderQA.requisites tender: %w", err)
	}
	if req.Title == "" && calcTitle != nil {
		req.Title = *calcTitle
	}
	if req.ClientName == "" && calcClient != nil {
		req.ClientName = *calcClient
	}
	return req, nil
}
