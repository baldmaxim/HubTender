// Package backfill переносит файлы из bytea в S3: Put → UPDATE storage_key, bytea = NULL
// (одна транзакция на строку). Идемпотентно: переносятся только строки с storage_key IS NULL
// и непустым bytea; обход по курсору id, упавшая строка не зацикливает прогон.
package backfill

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage"
)

// DefaultBatch — размер порции.
const DefaultBatch = 50

const xlsxMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Target описывает одну пару «bytea-колонка → storage_key».
type Target struct {
	Name     string // имя для флага --table
	Table    string
	DataCol  string
	KeyCol   string
	Area     string
	ScopeSQL string // SQL-выражение scope (номер тендера или id объекта)
	NameSQL  string // SQL-выражение имени файла для расширения ('' — по mime)
	MimeSQL  string // SQL-выражение типа содержимого
}

// Targets — все таблицы с файлами.
var Targets = []Target{
	{Name: "qa-attachments", Table: "tender_qa_attachments", DataCol: "content", KeyCol: "storage_key",
		Area: storage.AreaQAAttachments, ScopeSQL: "tender_number", NameSQL: "file_name", MimeSQL: "mime"},
	{Name: "qa-packages", Table: "tender_qa_packages", DataCol: "file_content", KeyCol: "storage_key",
		Area: storage.AreaQAPackages, ScopeSQL: "tender_number", NameSQL: "COALESCE(file_name, 'package.xlsx')", MimeSQL: "'" + xlsxMime + "'"},
	{Name: "qa-sources", Table: "tender_qa_sources", DataCol: "file_content", KeyCol: "storage_key",
		Area: storage.AreaQASources, ScopeSQL: "tender_number", NameSQL: "COALESCE(file_name, 'source.xlsx')", MimeSQL: "'" + xlsxMime + "'"},
	{Name: "object-documents", Table: "construction_object_documents", DataCol: "content", KeyCol: "storage_key",
		Area: storage.AreaObjectDocuments, ScopeSQL: "object_id::text", NameSQL: "file_name", MimeSQL: "mime"},
	{Name: "object-photos", Table: "construction_object_photos", DataCol: "content", KeyCol: "storage_key",
		Area: storage.AreaObjectPhotos, ScopeSQL: "object_id::text", NameSQL: "''", MimeSQL: "mime"},
	{Name: "object-photo-thumbs", Table: "construction_object_photos", DataCol: "thumb", KeyCol: "thumb_storage_key",
		Area: storage.AreaObjectPhotoThumbs, ScopeSQL: "object_id::text", NameSQL: "''", MimeSQL: "thumb_mime"},
}

// Options — параметры прогона.
type Options struct {
	Apply bool     // false — только подсчёт (dry-run)
	Batch int      // размер порции (по умолчанию 50)
	Limit int      // максимум строк на таблицу (0 — без лимита)
	Only  []string // имена Target (пусто — все)
}

// Stat — итог по одной таблице.
type Stat struct {
	Target  string
	Rows    int64
	Bytes   int64
	Moved   int
	Failed  int
	LastErr string
}

// Select возвращает цели по именам; неизвестное имя — ошибка.
func Select(only []string) ([]Target, error) {
	if len(only) == 0 {
		return Targets, nil
	}
	var out []Target
	for _, n := range only {
		n = strings.TrimSpace(n)
		found := false
		for _, t := range Targets {
			if t.Name == n {
				out = append(out, t)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("неизвестная таблица %q", n)
		}
	}
	return out, nil
}

// Run выполняет dry-run или перенос. store может быть nil только при Apply=false.
func Run(ctx context.Context, pool *pgxpool.Pool, store *storage.Storage, opt Options, progress func(Stat)) ([]Stat, error) {
	if opt.Apply && !store.Enabled() {
		return nil, errors.New("--apply требует включённого S3 (S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY)")
	}
	if opt.Batch <= 0 {
		opt.Batch = DefaultBatch
	}
	targets, err := Select(opt.Only)
	if err != nil {
		return nil, err
	}
	var stats []Stat
	for _, t := range targets {
		st := Stat{Target: t.Name}
		pending := fmt.Sprintf("%s IS NULL AND %s IS NOT NULL", t.KeyCol, t.DataCol)
		if err := pool.QueryRow(ctx, fmt.Sprintf(
			`SELECT count(*), COALESCE(sum(octet_length(%s)), 0)::bigint FROM public.%s WHERE %s`,
			t.DataCol, t.Table, pending)).Scan(&st.Rows, &st.Bytes); err != nil {
			return stats, fmt.Errorf("%s: подсчёт: %w", t.Name, err)
		}
		if opt.Apply {
			if err := moveTarget(ctx, pool, store, t, opt, &st); err != nil {
				stats = append(stats, st)
				return stats, err
			}
		}
		if progress != nil {
			progress(st)
		}
		stats = append(stats, st)
	}
	return stats, nil
}

func moveTarget(ctx context.Context, pool *pgxpool.Pool, store *storage.Storage, t Target, opt Options, st *Stat) error {
	pending := fmt.Sprintf("%s IS NULL AND %s IS NOT NULL", t.KeyCol, t.DataCol)
	cursor := "00000000-0000-0000-0000-000000000000"
	done := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch := opt.Batch
		if opt.Limit > 0 && opt.Limit-done < batch {
			batch = opt.Limit - done
		}
		if batch <= 0 {
			return nil
		}
		rows, err := pool.Query(ctx, fmt.Sprintf(
			`SELECT id::text FROM public.%s WHERE %s AND id > $1::uuid ORDER BY id LIMIT $2`, t.Table, pending), cursor, batch)
		if err != nil {
			return fmt.Errorf("%s: выборка: %w", t.Name, err)
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return fmt.Errorf("%s: выборка: %w", t.Name, err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("%s: выборка: %w", t.Name, err)
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			cursor = id
			done++
			moved, err := moveRow(ctx, pool, store, t, id)
			switch {
			case err != nil:
				st.Failed++
				st.LastErr = fmt.Sprintf("%s %s: %v", t.Name, id, err)
			case moved:
				st.Moved++
			}
		}
	}
}

// moveRow переносит одну строку; moved=false — строку уже перенесли/изменили (не ошибка).
func moveRow(ctx context.Context, pool *pgxpool.Pool, store *storage.Storage, t Target, id string) (moved bool, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var scope, name, mime string
	var data []byte
	err = tx.QueryRow(ctx, fmt.Sprintf(
		`SELECT %s, %s, %s, %s FROM public.%s WHERE id = $1::uuid AND %s IS NULL AND %s IS NOT NULL FOR UPDATE`,
		t.ScopeSQL, t.NameSQL, t.MimeSQL, t.DataCol, t.Table, t.KeyCol, t.DataCol), id).Scan(&scope, &name, &mime, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if name == "" {
		name = "file" + storage.ExtByMime(mime)
	}
	key, err := store.PutBytes(ctx, t.Area, scope, name, mime, data)
	if err != nil {
		return false, err
	}
	// Размер и содержимое сверяются чтением из S3 до обнуления bytea.
	got, err := store.ReadAll(ctx, key)
	if err != nil || !bytes.Equal(got, data) {
		store.DeleteQuiet(key)
		if err == nil {
			err = errors.New("содержимое в S3 не совпало с bytea")
		}
		return false, err
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(
		`UPDATE public.%s SET %s = $2, %s = NULL WHERE id = $1::uuid`, t.Table, t.KeyCol, t.DataCol), id, key); err != nil {
		store.DeleteQuiet(key)
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		store.DeleteQuiet(key)
		return false, err
	}
	return true, nil
}
