package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/storage"
)

// Вложения «Вопросов и уточнений» (байты в БД или в S3 по storage_key).

// QAInlineMimes — типы, которые разрешено показывать в браузере (inline).
var QAInlineMimes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
}

// QAAttachmentOwnerTypes — допустимые владельцы вложения.
var QAAttachmentOwnerTypes = map[string]bool{
	"question": true, "answer": true, "clarification": true, "import_row": true,
}

// QAAttachmentInput — проверенные данные загрузки.
type QAAttachmentInput struct {
	OwnerType  string
	OwnerID    string
	FileName   string
	Mime       string
	SHA256     string
	Content    []byte
	IsExternal bool
	Origin     string
	// AuthorizeQuestion — проверка права добавить вложение к вопросу (владелец question):
	// получает автора и статус вопроса; ошибка — отказ. nil — без проверки.
	AuthorizeQuestion func(authorID *string, status string) error
}

// QAAttachmentTarget — что удаляется: владелец, автор вложения и (для вопроса) его статус.
type QAAttachmentTarget struct {
	OwnerType      string
	CreatedBy      string
	QuestionStatus string
}

const qaAttachmentMetaCols = `a.id::text, a.owner_type, a.owner_id::text, a.file_name, a.mime, a.size_bytes,
	a.is_external, a.origin, a.created_at, a.created_by::text, u.full_name`

func scanQAAttachmentMeta(row pgx.Row) (QAAttachmentMeta, error) {
	var m QAAttachmentMeta
	err := row.Scan(&m.ID, &m.OwnerType, &m.OwnerID, &m.FileName, &m.Mime, &m.SizeBytes,
		&m.IsExternal, &m.Origin, &m.CreatedAt, &m.CreatedBy, &m.CreatedByName)
	m.Inline = QAInlineMimes[m.Mime]
	return m, err
}

// qaAttachmentsOf — вложения указанных владельцев одного типа (в рамках тендера).
func qaAttachmentsOf(ctx context.Context, q Querier, tenderNumber, ownerType string, ownerIDs []string) ([]QAAttachmentMeta, error) {
	rows, err := q.Query(ctx, `
		SELECT `+qaAttachmentMetaCols+`
		FROM public.tender_qa_attachments a
		LEFT JOIN public.users u ON u.id = a.created_by
		WHERE a.tender_number = $1 AND a.owner_type = $2 AND a.owner_id = ANY($3::uuid[])
		ORDER BY a.created_at, a.id`, tenderNumber, ownerType, ownerIDs)
	if err != nil {
		return nil, fmt.Errorf("tenderQA.attachments: %w", err)
	}
	defer rows.Close()
	out := []QAAttachmentMeta{}
	for rows.Next() {
		m, err := scanQAAttachmentMeta(rows)
		if err != nil {
			return nil, fmt.Errorf("tenderQA.attachments scan: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// qaOwnerExists проверяет, что владелец вложения существует в этом тендере.
func qaOwnerExists(ctx context.Context, q Querier, tenderNumber, ownerType, ownerID string) (bool, error) {
	var sql string
	switch ownerType {
	case "question":
		sql = `SELECT EXISTS (SELECT 1 FROM public.tender_qa_questions WHERE id = $2::uuid AND tender_number = $1)`
	case "answer":
		sql = `SELECT EXISTS (SELECT 1 FROM public.tender_qa_answers WHERE id = $2::uuid AND tender_number = $1)`
	case "clarification":
		sql = `SELECT EXISTS (SELECT 1 FROM public.tender_qa_clarifications WHERE id = $2::uuid AND tender_number = $1)`
	case "import_row":
		sql = `SELECT EXISTS (SELECT 1 FROM public.tender_qa_import_rows r
			JOIN public.tender_qa_sources s ON s.id = r.source_id
			WHERE r.id = $2::uuid AND s.tender_number = $1)`
	default:
		return false, nil
	}
	var ok bool
	if err := q.QueryRow(ctx, sql, tenderNumber, ownerID).Scan(&ok); err != nil {
		return false, fmt.Errorf("tenderQA.ownerExists: %w", err)
	}
	return ok, nil
}

// CreateAttachment сохраняет вложение; владельца в этом тендере нет — QA_NOT_FOUND.
func (r *TenderQARepo) CreateAttachment(ctx context.Context, tenderNumber, userID string, in QAAttachmentInput) (*QAAttachmentMeta, error) {
	if !QAAttachmentOwnerTypes[in.OwnerType] || !IsQAUUID(in.OwnerID) {
		return nil, NewQAError(QACodeValidation, "Некорректный владелец вложения")
	}
	var meta QAAttachmentMeta
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		ok, err := qaOwnerExists(ctx, tx, tenderNumber, in.OwnerType, in.OwnerID)
		if err != nil {
			return err
		}
		if !ok {
			return NewQAError(QACodeNotFound, "Владелец вложения не найден в этом тендере")
		}
		if in.OwnerType == "question" && in.AuthorizeQuestion != nil {
			var authorID *string
			var status string
			if err := tx.QueryRow(ctx, `SELECT author_id::text, status FROM public.tender_qa_questions WHERE id = $1::uuid`,
				in.OwnerID).Scan(&authorID, &status); err != nil {
				return fmt.Errorf("tenderQA.CreateAttachment question: %w", err)
			}
			if err := in.AuthorizeQuestion(authorID, status); err != nil {
				return err
			}
		}
		content, key, err := qaFilesFor(tx).store(ctx, storage.AreaQAAttachments, tenderNumber, in.FileName, in.Mime, in.Content)
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.tender_qa_attachments
				(tender_number, owner_type, owner_id, file_name, mime, size_bytes, sha256, content, storage_key, is_external, origin, created_by)
			VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::uuid)
			RETURNING id::text`,
			tenderNumber, in.OwnerType, in.OwnerID, in.FileName, in.Mime, len(in.Content), in.SHA256, content, key,
			in.IsExternal, in.Origin, userID).Scan(&id); err != nil {
			return fmt.Errorf("tenderQA.CreateAttachment insert: %w", err)
		}
		if err := qaAudit(ctx, tx, tenderNumber, in.OwnerType, in.OwnerID, "attachment.upload", userID,
			map[string]any{"attachment_id": id, "file_name": in.FileName, "size_bytes": len(in.Content)}); err != nil {
			return err
		}
		meta, err = scanQAAttachmentMeta(tx.QueryRow(ctx, `
			SELECT `+qaAttachmentMetaCols+`
			FROM public.tender_qa_attachments a LEFT JOIN public.users u ON u.id = a.created_by
			WHERE a.id = $1::uuid`, id))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &meta, nil
}

// GetAttachment возвращает вложение вместе с байтами; nil — нет такого в тендере.
func (r *TenderQARepo) GetAttachment(ctx context.Context, tenderNumber, attachmentID string) (*QAAttachmentFile, error) {
	if !IsQAUUID(attachmentID) {
		return nil, nil
	}
	var f QAAttachmentFile
	var m QAAttachmentMeta
	var key *string
	err := r.pool.QueryRow(ctx, `
		SELECT `+qaAttachmentMetaCols+`, a.sha256, a.content, a.storage_key
		FROM public.tender_qa_attachments a
		LEFT JOIN public.users u ON u.id = a.created_by
		WHERE a.id = $1::uuid AND a.tender_number = $2`, attachmentID, tenderNumber,
	).Scan(&m.ID, &m.OwnerType, &m.OwnerID, &m.FileName, &m.Mime, &m.SizeBytes,
		&m.IsExternal, &m.Origin, &m.CreatedAt, &m.CreatedBy, &m.CreatedByName, &f.SHA256, &f.Content, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderQA.GetAttachment: %w", err)
	}
	m.Inline = QAInlineMimes[m.Mime]
	f.QAAttachmentMeta = m
	f.Open = openerFor(r.files, key)
	return &f, nil
}

// DeleteAttachment удаляет вложение. authorize получает владельца, автора вложения
// и статус вопроса-владельца и решает, можно ли удалять (ошибка — отказ); nil-результат — вложения нет.
func (r *TenderQARepo) DeleteAttachment(ctx context.Context, tenderNumber, attachmentID, userID string,
	authorize func(t QAAttachmentTarget) error) (bool, error) {
	if !IsQAUUID(attachmentID) {
		return false, nil
	}
	found := false
	err := r.withQATx(ctx, userID, func(tx pgx.Tx) error {
		var ownerType, ownerID, fileName string
		var createdBy, storageKey *string
		err := tx.QueryRow(ctx, `
			SELECT owner_type, owner_id::text, file_name, created_by::text, storage_key
			FROM public.tender_qa_attachments
			WHERE id = $1::uuid AND tender_number = $2 FOR UPDATE`, attachmentID, tenderNumber,
		).Scan(&ownerType, &ownerID, &fileName, &createdBy, &storageKey)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tenderQA.DeleteAttachment select: %w", err)
		}
		found = true
		author := ""
		if createdBy != nil {
			author = *createdBy
		}
		target := QAAttachmentTarget{OwnerType: ownerType, CreatedBy: author}
		if ownerType == "question" {
			if err := tx.QueryRow(ctx, `SELECT status FROM public.tender_qa_questions WHERE id = $1::uuid`,
				ownerID).Scan(&target.QuestionStatus); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("tenderQA.DeleteAttachment question: %w", err)
			}
		}
		if err := authorize(target); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.tender_qa_attachments WHERE id = $1::uuid`, attachmentID); err != nil {
			return fmt.Errorf("tenderQA.DeleteAttachment delete: %w", err)
		}
		if storageKey != nil {
			qaFilesFor(tx).dropAfterCommit(*storageKey)
		}
		return qaAudit(ctx, tx, tenderNumber, ownerType, ownerID, "attachment.delete", userID,
			map[string]any{"attachment_id": attachmentID, "file_name": fileName})
	})
	if err != nil {
		return false, err
	}
	return found, nil
}
