package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage"
)

// «КП тендера» (docs/TENDER_KP.md): файлы коммерческих предложений по номеру тендера.
// Содержимое — только в S3 (storage_key обязателен).

// ErrKPFileExists — в разделе уже есть файл с таким именем (без учёта регистра).
var ErrKPFileExists = errors.New("kp file already exists")

const pgUniqueViolation = "23505"

// TenderKPRepo — хранилище метаданных КП тендера.
type TenderKPRepo struct {
	pool  *pgxpool.Pool
	files *storage.Storage // nil — S3 выключен
}

// NewTenderKPRepo creates a TenderKPRepo.
func NewTenderKPRepo(pool *pgxpool.Pool) *TenderKPRepo { return &TenderKPRepo{pool: pool} }

// SetFileStore подключает S3 (nil — выключить).
func (r *TenderKPRepo) SetFileStore(files *storage.Storage) { r.files = files }

// FileStore возвращает подключённое хранилище (nil — S3 выключен).
func (r *TenderKPRepo) FileStore() *storage.Storage { return r.files }

// KPFile — файл КП в виде, который отдаёт API (JSON snake_case).
type KPFile struct {
	ID               string     `json:"id"`
	Folder           string     `json:"folder"`
	FileName         string     `json:"file_name"`
	Mime             string     `json:"mime"`
	SizeBytes        int64      `json:"size_bytes"`
	SHA256           string     `json:"sha256"`
	Origin           string     `json:"origin"`
	SourceModifiedAt *time.Time `json:"source_modified_at"`
	CreatedAt        time.Time  `json:"created_at"`
	CreatedByName    *string    `json:"created_by_name"`
	CanDelete        bool       `json:"can_delete"`

	CreatedBy *string `json:"-"` // автор (users.id); NULL у перенесённых
}

// KPFileInput — новая строка; файл уже лежит в S3 под StorageKey.
type KPFileInput struct {
	TenderNumber     string
	Folder           string
	FileName         string
	Mime             string
	SizeBytes        int64
	SHA256           string
	StorageKey       string
	Origin           string // portal | gdrive
	SourcePath       string // пусто — NULL
	SourceModifiedAt *time.Time
	CreatedBy        string // users.id; пусто — NULL
}

// KPFileContent — файл для отдачи: метаданные и ленивое открытие тела из S3.
type KPFileContent struct {
	KPFile
	Open FileOpener
}

const kpFileCols = `f.id::text, f.folder, f.file_name, f.mime, f.size_bytes, f.sha256, f.origin,
	f.source_modified_at, f.created_at, f.created_by::text, u.full_name`

// scanKPFile читает kpFileCols и дополнительные колонки extra (например, storage_key).
func scanKPFile(row pgx.Row, extra ...any) (KPFile, error) {
	var f KPFile
	dst := append([]any{&f.ID, &f.Folder, &f.FileName, &f.Mime, &f.SizeBytes, &f.SHA256, &f.Origin,
		&f.SourceModifiedAt, &f.CreatedAt, &f.CreatedBy, &f.CreatedByName}, extra...)
	err := row.Scan(dst...)
	f.CreatedAt = f.CreatedAt.UTC()
	if f.SourceModifiedAt != nil {
		t := f.SourceModifiedAt.UTC()
		f.SourceModifiedAt = &t
	}
	return f, err
}

// List возвращает файлы тендера: по разделу, затем по имени без учёта регистра.
func (r *TenderKPRepo) List(ctx context.Context, tenderNumber string) ([]KPFile, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+kpFileCols+`
		FROM public.tender_kp_files f
		LEFT JOIN public.users u ON u.id = f.created_by
		WHERE btrim(f.tender_number) = $1
		ORDER BY f.folder, lower(f.file_name), f.id`, tenderNumber)
	if err != nil {
		return nil, fmt.Errorf("tenderKP.List: %w", err)
	}
	defer rows.Close()
	out := []KPFile{}
	for rows.Next() {
		f, err := scanKPFile(rows)
		if err != nil {
			return nil, fmt.Errorf("tenderKP.List scan: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Exists — есть ли файл (номер, раздел, имя без учёта регистра); условие совпадает
// с уникальным индексом tender_kp_files_name_uq.
func (r *TenderKPRepo) Exists(ctx context.Context, tenderNumber, folder, fileName string) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public.tender_kp_files
			WHERE btrim(tender_number) = $1 AND folder = $2 AND lower(file_name) = lower($3))`,
		tenderNumber, folder, fileName).Scan(&ok); err != nil {
		return false, fmt.Errorf("tenderKP.Exists: %w", err)
	}
	return ok, nil
}

// Create вставляет строку. Дубль (номер, раздел, имя) — ErrKPFileExists.
func (r *TenderKPRepo) Create(ctx context.Context, in KPFileInput) (*KPFile, error) {
	f, err := scanKPFile(r.pool.QueryRow(ctx, `
		WITH f AS (
			INSERT INTO public.tender_kp_files
				(tender_number, folder, file_name, mime, size_bytes, sha256, storage_key,
				 origin, source_path, source_modified_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, NULLIF($11, '')::uuid)
			RETURNING *)
		SELECT `+kpFileCols+`
		FROM f LEFT JOIN public.users u ON u.id = f.created_by`,
		in.TenderNumber, in.Folder, in.FileName, in.Mime, in.SizeBytes, in.SHA256, in.StorageKey,
		in.Origin, in.SourcePath, in.SourceModifiedAt, in.CreatedBy))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return nil, ErrKPFileExists
		}
		return nil, fmt.Errorf("tenderKP.Create: %w", err)
	}
	return &f, nil
}

// Get возвращает файл тендера; nil — такого нет (в том числе чужого тендера).
func (r *TenderKPRepo) Get(ctx context.Context, tenderNumber, id string) (*KPFileContent, error) {
	if !IsQAUUID(id) {
		return nil, nil
	}
	var key string
	f, err := scanKPFile(r.pool.QueryRow(ctx, `
		SELECT `+kpFileCols+`, f.storage_key
		FROM public.tender_kp_files f
		LEFT JOIN public.users u ON u.id = f.created_by
		WHERE f.id = $1::uuid AND btrim(f.tender_number) = $2`, id, tenderNumber), &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tenderKP.Get: %w", err)
	}
	return &KPFileContent{KPFile: f, Open: openerFor(r.files, &key)}, nil
}

// Delete удаляет строку, затем объект из S3. authorize получает файл и решает, можно ли
// удалять (ошибка — отказ). found=false — файла нет в этом тендере.
func (r *TenderKPRepo) Delete(ctx context.Context, tenderNumber, id string, authorize func(f KPFile) error) (bool, error) {
	if !IsQAUUID(id) {
		return false, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("tenderKP.Delete begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var key string
	f, err := scanKPFile(tx.QueryRow(ctx, `
		SELECT `+kpFileCols+`, f.storage_key
		FROM public.tender_kp_files f
		LEFT JOIN public.users u ON u.id = f.created_by
		WHERE f.id = $1::uuid AND btrim(f.tender_number) = $2
		FOR UPDATE OF f`, id, tenderNumber), &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("tenderKP.Delete select: %w", err)
	}
	if err := authorize(f); err != nil {
		return true, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.tender_kp_files WHERE id = $1::uuid`, id); err != nil {
		return true, fmt.Errorf("tenderKP.Delete delete: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return true, fmt.Errorf("tenderKP.Delete commit: %w", err)
	}
	r.files.DeleteQuiet(key)
	return true, nil
}
