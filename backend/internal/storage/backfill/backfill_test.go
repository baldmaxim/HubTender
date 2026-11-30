package backfill

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage/storagetest"
)

const dbEnv = "HUBTENDER_TEST_DATABASE_URL"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv(dbEnv)
	if dsn == "" {
		t.Skipf("%s не задан — интеграционный тест пропущен", dbEnv)
	}
	name := dsn
	if i := strings.IndexByte(name, '?'); i >= 0 {
		name = name[:i]
	}
	if !strings.Contains(strings.ToLower(name[strings.LastIndexByte(name, '/')+1:]), "test") {
		t.Fatalf("%s: имя БД должно содержать «test» (защита от прода)", dbEnv)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestStorageBackfill(t *testing.T) {
	pool := testPool(t)
	store := storagetest.MinIO(t)
	ctx := context.Background()
	tn := "bf-" + strings.ReplaceAll(t.Name(), "/", "_")

	var objID string
	if err := pool.QueryRow(ctx, `INSERT INTO public.construction_objects (name, address) VALUES ('Backfill', 'a') RETURNING id::text`).Scan(&objID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.construction_objects WHERE id = $1::uuid`, objID)
		_, _ = pool.Exec(ctx, `DELETE FROM public.tender_qa_attachments WHERE tender_number = $1`, tn)
	})

	att := bytes.Repeat([]byte("a"), 3000)
	doc := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{1}, 500)...)
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3}
	var attIDs [3]string
	for i := range attIDs {
		if err := pool.QueryRow(ctx, `
			INSERT INTO public.tender_qa_attachments (tender_number, owner_type, owner_id, file_name, mime, size_bytes, sha256, content)
			VALUES ($1, 'question', gen_random_uuid(), 'a.txt', 'text/plain', $2, 'x', $3) RETURNING id::text`,
			tn, len(att), att).Scan(&attIDs[i]); err != nil {
			t.Fatal(err)
		}
	}
	var docID, photoID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO public.construction_object_documents (object_id, file_name, mime, content, size_bytes)
		VALUES ($1::uuid, 'doc.pdf', 'application/pdf', $2, $3) RETURNING id::text`, objID, doc, len(doc)).Scan(&docID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO public.construction_object_photos (object_id, mime, content, thumb_mime, thumb, width, height, size_bytes)
		VALUES ($1::uuid, 'image/jpeg', $2, 'image/jpeg', $2, 1, 1, $3) RETURNING id::text`, objID, jpg, len(jpg)).Scan(&photoID); err != nil {
		t.Fatal(err)
	}

	// dry-run: ничего не меняет, считает.
	stats, err := Run(ctx, pool, nil, Options{Only: []string{"qa-attachments", "object-documents", "object-photos", "object-photo-thumbs"}}, nil)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if stats[0].Rows < 3 || stats[1].Rows < 1 || stats[2].Rows < 1 || stats[3].Rows < 1 || stats[0].Moved != 0 {
		t.Fatalf("dry-run статистика: %+v", stats)
	}
	var still int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1 AND content IS NOT NULL`, tn).Scan(&still)
	if still != 3 {
		t.Fatalf("dry-run изменил данные: %d", still)
	}

	// apply с лимитом 2 на таблицу, порция 1: переносятся ровно две СВОИ-или-чужие строки, но не больше двух.
	// Чтобы тест не зависел от чужих строк в тестовой БД, лимит проверяем по общему числу перенесённых.
	stats, err = Run(ctx, pool, store, Options{Apply: true, Batch: 1, Limit: 2, Only: []string{"qa-attachments"}}, nil)
	if err != nil || stats[0].Moved != 2 || stats[0].Failed != 0 {
		t.Fatalf("apply с лимитом: %+v %v", stats, err)
	}

	// Полный apply: остаток; повторный — ничего (идемпотентность).
	only := []string{"qa-attachments", "object-documents", "object-photos", "object-photo-thumbs"}
	if stats, err = Run(ctx, pool, store, Options{Apply: true, Only: only}, nil); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for _, s := range stats {
		if s.Failed != 0 {
			t.Fatalf("ошибки переноса: %+v", s)
		}
	}
	stats, err = Run(ctx, pool, store, Options{Apply: true, Only: only}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stats {
		if s.Rows != 0 || s.Moved != 0 {
			t.Fatalf("повторный прогон не пуст: %+v", s)
		}
	}

	// Проверка результата: bytea обнулены, объекты в S3 совпадают.
	check := func(sql, id string, want []byte) {
		t.Helper()
		var key *string
		var has bool
		if err := pool.QueryRow(ctx, sql, id).Scan(&has, &key); err != nil {
			t.Fatal(err)
		}
		if has || key == nil {
			t.Fatalf("%s: bytea=%v key=%v", id, has, key)
		}
		got, err := store.ReadAll(ctx, *key)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: содержимое в S3: %v", id, err)
		}
		store.DeleteQuiet(*key)
	}
	for _, id := range attIDs {
		check(`SELECT content IS NOT NULL, storage_key FROM public.tender_qa_attachments WHERE id = $1::uuid`, id, att)
	}
	check(`SELECT content IS NOT NULL, storage_key FROM public.construction_object_documents WHERE id = $1::uuid`, docID, doc)
	check(`SELECT content IS NOT NULL, storage_key FROM public.construction_object_photos WHERE id = $1::uuid`, photoID, jpg)
	check(`SELECT thumb IS NOT NULL, thumb_storage_key FROM public.construction_object_photos WHERE id = $1::uuid`, photoID, jpg)
}

func TestStorageBackfillSelectUnknownTable(t *testing.T) {
	if _, err := Select([]string{"nope"}); err == nil {
		t.Fatal("ожидалась ошибка для неизвестной таблицы")
	}
}

func TestStorageBackfillApplyNeedsS3(t *testing.T) {
	if _, err := Run(context.Background(), nil, nil, Options{Apply: true}, nil); err == nil {
		t.Fatal("--apply без S3 должен падать")
	}
}
