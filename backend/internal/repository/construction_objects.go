package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/su10/hubtender/backend/internal/storage"
)

// ErrConstructionObjectNotFound — строки с таким id нет в construction_objects.
var ErrConstructionObjectNotFound = errors.New("construction object not found")

// ConstructionObjectsRepo — CRUD таблицы «Объекты» (public.construction_objects).
type ConstructionObjectsRepo struct {
	pool  *pgxpool.Pool
	files *storage.Storage // nil — S3 выключен; нужен для чистки файлов при удалении объекта
}

// SetFileStore подключает S3 (nil — выключить).
func (r *ConstructionObjectsRepo) SetFileStore(files *storage.Storage) { r.files = files }

// storageKeys — ключи S3 всех фото, миниатюр и документов объекта (пусто при выключенном S3).
func (r *ConstructionObjectsRepo) storageKeys(ctx context.Context, objectID string) []string {
	if !r.files.Enabled() {
		return nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT k FROM (
			SELECT storage_key AS k FROM public.construction_object_photos WHERE object_id = $1::uuid
			UNION ALL SELECT thumb_storage_key FROM public.construction_object_photos WHERE object_id = $1::uuid
			UNION ALL SELECT storage_key FROM public.construction_object_documents WHERE object_id = $1::uuid
		) t WHERE k IS NOT NULL`, objectID)
	if err != nil {
		log.Warn().Err(err).Str("object_id", objectID).Msg("storage: не удалось получить ключи файлов объекта")
		return nil
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil {
			keys = append(keys, k)
		}
	}
	return keys
}

// NewConstructionObjectsRepo creates a ConstructionObjectsRepo.
func NewConstructionObjectsRepo(pool *pgxpool.Pool) *ConstructionObjectsRepo {
	return &ConstructionObjectsRepo{pool: pool}
}

// ConstructionObjectRow — объект строительства в ответе API.
type ConstructionObjectRow struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Area              *float64  `json:"area"`
	Address           string    `json:"address"`
	Customer          *string   `json:"customer"`
	Latitude          *float64  `json:"latitude"`
	Longitude         *float64  `json:"longitude"`
	Status            string    `json:"status"`
	ProjectID         *string   `json:"project_id"`
	ProjectName       *string   `json:"project_name"`
	CommissioningDate *string   `json:"commissioning_date"`
	CommissioningFrom *string   `json:"commissioning_start_date"`
	SortOrder         int       `json:"sort_order"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	PhotoCount        int       `json:"photo_count"`
	CoverPhotoID      *string   `json:"cover_photo_id"`
	DocumentCount     int       `json:"document_count"`
}

// ConstructionObjectInput — уже проверенные и подрезанные поля для записи.
type ConstructionObjectInput struct {
	Name              string
	Area              *float64
	Address           string
	Customer          *string
	Latitude          *float64
	Longitude         *float64
	Status            string
	ProjectID         *string
	CommissioningDate *string
	CommissioningFrom *string
}

// Список полей Obj поверх алиаса o (строка таблицы) и LEFT JOIN projects p.
const constructionObjectCols = `
	o.id::text, o.name, o.area::float8, o.address, o.customer, o.latitude, o.longitude,
	o.status, o.project_id::text, p.name,
	to_char(o.commissioning_date, 'YYYY-MM-DD'),
	to_char(o.commissioning_start_date, 'YYYY-MM-DD'),
	o.sort_order, o.created_at, o.updated_at,
	(SELECT count(*)::int FROM public.construction_object_photos ph WHERE ph.object_id = o.id),
	(SELECT ph.id::text FROM public.construction_object_photos ph WHERE ph.object_id = o.id
	 ORDER BY ph.sort_order, ph.created_at LIMIT 1),
	(SELECT count(*)::int FROM public.construction_object_documents d WHERE d.object_id = o.id)`

func scanConstructionObject(row pgx.Row) (*ConstructionObjectRow, error) {
	var o ConstructionObjectRow
	if err := row.Scan(
		&o.ID, &o.Name, &o.Area, &o.Address, &o.Customer, &o.Latitude, &o.Longitude,
		&o.Status, &o.ProjectID, &o.ProjectName, &o.CommissioningDate, &o.CommissioningFrom,
		&o.SortOrder, &o.CreatedAt, &o.UpdatedAt, &o.PhotoCount, &o.CoverPhotoID, &o.DocumentCount,
	); err != nil {
		return nil, err
	}
	return &o, nil
}

// List возвращает все объекты: сначала текущие, затем по sort_order и названию.
func (r *ConstructionObjectsRepo) List(ctx context.Context) ([]ConstructionObjectRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+constructionObjectCols+`
		FROM public.construction_objects o
		LEFT JOIN public.projects p ON p.id = o.project_id
		ORDER BY (o.status = 'current') DESC, o.sort_order, o.name
	`)
	if err != nil {
		return nil, fmt.Errorf("constructionObjectsRepo.List: %w", err)
	}
	defer rows.Close()
	out := make([]ConstructionObjectRow, 0)
	for rows.Next() {
		o, err := scanConstructionObject(rows)
		if err != nil {
			return nil, fmt.Errorf("constructionObjectsRepo.List scan: %w", err)
		}
		out = append(out, *o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("constructionObjectsRepo.List rows: %w", err)
	}
	return out, nil
}

// Create вставляет объект в конец списка (sort_order = max + 1).
func (r *ConstructionObjectsRepo) Create(ctx context.Context, in ConstructionObjectInput, createdBy *string) (*ConstructionObjectRow, error) {
	o, err := scanConstructionObject(r.pool.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO public.construction_objects (
				name, area, address, latitude, longitude, status,
				project_id, commissioning_date, sort_order, created_by, customer, commissioning_start_date
			) VALUES (
				$1, $2::numeric, $3, $4, $5, $6,
				$7::uuid, $8::date,
				(SELECT COALESCE(MAX(sort_order), 0) + 1 FROM public.construction_objects),
				$9::uuid, $10, $11::date
			)
			RETURNING *
		)
		SELECT `+constructionObjectCols+`
		FROM ins o
		LEFT JOIN public.projects p ON p.id = o.project_id
	`,
		in.Name, in.Area, in.Address, in.Latitude, in.Longitude, in.Status,
		in.ProjectID, in.CommissioningDate, createdBy, in.Customer, in.CommissioningFrom,
	))
	if err != nil {
		return nil, fmt.Errorf("constructionObjectsRepo.Create: %w", err)
	}
	return o, nil
}

// Update полностью заменяет поля Input; нет строки — ErrConstructionObjectNotFound.
func (r *ConstructionObjectsRepo) Update(ctx context.Context, id string, in ConstructionObjectInput) (*ConstructionObjectRow, error) {
	o, err := scanConstructionObject(r.pool.QueryRow(ctx, `
		WITH upd AS (
			UPDATE public.construction_objects
			SET name               = $1,
			    area               = $2::numeric,
			    address            = $3,
			    latitude           = $4,
			    longitude          = $5,
			    status             = $6,
			    project_id         = $7::uuid,
			    commissioning_date = $8::date,
			    customer           = $10,
			    commissioning_start_date = $11::date
			WHERE id = $9::uuid
			RETURNING *
		)
		SELECT `+constructionObjectCols+`
		FROM upd o
		LEFT JOIN public.projects p ON p.id = o.project_id
	`,
		in.Name, in.Area, in.Address, in.Latitude, in.Longitude, in.Status,
		in.ProjectID, in.CommissioningDate, id, in.Customer, in.CommissioningFrom,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConstructionObjectNotFound
		}
		return nil, fmt.Errorf("constructionObjectsRepo.Update: %w", err)
	}
	return o, nil
}

// Delete удаляет объект; нет строки — ErrConstructionObjectNotFound.
func (r *ConstructionObjectsRepo) Delete(ctx context.Context, id string) error {
	keys := r.storageKeys(ctx, id) // фото и документы уйдут каскадом — ключи берём до удаления
	tag, err := r.pool.Exec(ctx, `DELETE FROM public.construction_objects WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("constructionObjectsRepo.Delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrConstructionObjectNotFound
	}
	r.files.DeleteQuiet(keys...)
	return nil
}
