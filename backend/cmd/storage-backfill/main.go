// Команда storage-backfill переносит файлы портала из PostgreSQL (bytea) в S3.
//
//	go run ./cmd/storage-backfill                 # dry-run (по умолчанию): строки и байты по таблицам
//	go run ./cmd/storage-backfill --apply         # перенос порциями по 50
//	go run ./cmd/storage-backfill --apply --limit 100 --table qa-attachments --table object-photos
//
// Окружение: DATABASE_URL; для --apply ещё S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY,
// S3_ENDPOINT, S3_REGION, S3_PATH_STYLE, S3_PREFIX. Файл .env команда не читает —
// переменные задаёт оператор. Секреты не печатаются.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/internal/storage/backfill"
)

type tableFlag []string

func (t *tableFlag) String() string     { return strings.Join(*t, ",") }
func (t *tableFlag) Set(v string) error { *t = append(*t, strings.Split(v, ",")...); return nil }

func main() {
	var tables tableFlag
	apply := flag.Bool("apply", false, "перенести файлы (без флага — dry-run)")
	dry := flag.Bool("dry-run", false, "только подсчёт (по умолчанию)")
	batch := flag.Int("batch", backfill.DefaultBatch, "размер порции")
	limit := flag.Int("limit", 0, "максимум строк на таблицу (0 — без лимита)")
	flag.Var(&tables, "table", "ограничить таблицей: qa-attachments, qa-packages, qa-sources, object-documents, object-photos, object-photo-thumbs (можно несколько раз)")
	flag.Parse()
	if *apply && *dry {
		fail("--apply и --dry-run несовместимы")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fail("DATABASE_URL не задан")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fail("подключение к БД: " + err.Error())
	}
	defer pool.Close()

	var store *storage.Storage
	if *apply {
		cfg := storage.Config{
			Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"),
			Prefix: os.Getenv("S3_PREFIX"),
		}
		cfg.PathStyle = storage.ParsePathStyle(os.Getenv("S3_PATH_STYLE"), cfg.Endpoint)
		if store, err = storage.NewFromConfig(ctx, cfg); err != nil {
			fail("S3: " + err.Error())
		}
		if !store.Enabled() {
			fail("S3 выключен: задайте S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY")
		}
		if err := store.Ping(ctx); err != nil {
			fail("S3 недоступен: " + err.Error())
		}
		fmt.Printf("S3: bucket=%s, prefix=%s\n", cfg.Bucket, store.Prefix())
	}

	mode := "dry-run"
	if *apply {
		mode = "apply"
	}
	fmt.Printf("режим: %s, порция: %d, лимит на таблицу: %d\n", mode, *batch, *limit)
	stats, err := backfill.Run(ctx, pool, store, backfill.Options{Apply: *apply, Batch: *batch, Limit: *limit, Only: tables}, func(s backfill.Stat) {
		if *apply {
			fmt.Printf("%-20s к переносу было: %d строк, %s; перенесено: %d, ошибок: %d\n", s.Target, s.Rows, human(s.Bytes), s.Moved, s.Failed)
			return
		}
		fmt.Printf("%-20s %d строк, %s\n", s.Target, s.Rows, human(s.Bytes))
	})
	for _, s := range stats {
		if s.LastErr != "" {
			fmt.Fprintf(os.Stderr, "последняя ошибка: %s\n", s.LastErr)
		}
	}
	if err != nil {
		fail(err.Error())
	}
	for _, s := range stats {
		if s.Failed > 0 {
			os.Exit(1)
		}
	}
}

func human(n int64) string {
	const mb = 1 << 20
	return fmt.Sprintf("%.1f МБ", float64(n)/mb)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "storage-backfill:", msg)
	os.Exit(2)
}
