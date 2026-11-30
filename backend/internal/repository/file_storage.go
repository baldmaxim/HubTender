package repository

import (
	"context"
	"io"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/su10/hubtender/backend/internal/storage"
)

// Файлы в S3 (docs/RUNTIME_ENV.md, миграция 2026_12_file_storage_s3.sql).
//
// Репозитории хранят файл либо в bytea, либо в S3 (storage_key). Хранилище
// подключается сеттером SetFileStore; nil — S3 выключен, всё как раньше.

// FileOpener лениво открывает тело файла из S3: хендлер вызывает его только
// после проверки If-None-Match и до WriteHeader(200), чтобы сбой хранилища
// отдавался 502, а не оборванным ответом.
type FileOpener func(ctx context.Context) (io.ReadCloser, int64, error)

// opener строит FileOpener для ключа; nil-ключ — файла в S3 нет.
func openerFor(files *storage.Storage, key *string) FileOpener {
	if key == nil || *key == "" {
		return nil
	}
	k := *key
	return func(ctx context.Context) (io.ReadCloser, int64, error) {
		return files.Open(ctx, k)
	}
}

// strPtr возвращает nil для пустой строки (для NULL в storage_key).
func keyOrNil(key string) *string {
	if key == "" {
		return nil
	}
	return &key
}

// qaFileTx отслеживает объекты S3 одной транзакции: залитые при откате удаляются,
// «осиротевшие» удалением строк — после коммита. Все ошибки удаления — только в лог.
type qaFileTx struct {
	files *storage.Storage
	put   []string
	drop  []string
}

// qaFileTxs — трекеры активных транзакций (ключ — pgx.Tx). Замыкания withQATx
// захватывают свой ctx, поэтому передать трекер через контекст нельзя.
var qaFileTxs sync.Map

// qaFilesFor возвращает трекер транзакции; без трекера — пустой (S3 выключен).
func qaFilesFor(tx pgx.Tx) *qaFileTx {
	if ft, ok := qaFileTxs.Load(tx); ok {
		return ft.(*qaFileTx)
	}
	return &qaFileTx{}
}

func (t *qaFileTx) enabled() bool { return t != nil && t.files.Enabled() }

// putBytes кладёт файл в S3 и запоминает ключ для отката.
func (t *qaFileTx) putBytes(ctx context.Context, area, scope, fileName, contentType string, data []byte) (string, error) {
	key, err := t.files.PutBytes(ctx, area, scope, fileName, contentType, data)
	if err != nil {
		return "", err
	}
	t.put = append(t.put, key)
	return key, nil
}

// discard сразу удаляет только что залитый, но ненужный объект (например, дубль по ON CONFLICT).
func (t *qaFileTx) discard(key string) {
	t.files.DeleteQuiet(key)
}

// dropAfterCommit планирует удаление объектов, на которые больше нет строк.
func (t *qaFileTx) dropAfterCommit(keys ...string) {
	for _, k := range keys {
		if k != "" {
			t.drop = append(t.drop, k)
		}
	}
}

func (t *qaFileTx) onCommit()   { t.files.DeleteQuiet(t.drop...) }
func (t *qaFileTx) onRollback() { t.files.DeleteQuiet(t.put...) }

// store готовит файл к записи: при включённом S3 кладёт его в хранилище и возвращает
// (nil, &key), иначе (data, nil) — байты уходят в bytea.
func (t *qaFileTx) store(ctx context.Context, area, scope, fileName, contentType string, data []byte) ([]byte, *string, error) {
	if !t.enabled() {
		return data, nil, nil
	}
	key, err := t.putBytes(ctx, area, scope, fileName, contentType, data)
	if err != nil {
		return nil, nil, err
	}
	return nil, &key, nil
}

const qaXlsxMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// qaDeleteAttachmentRows выполняет DELETE ... RETURNING storage_key по вложениям и
// планирует удаление их объектов из S3 после коммита.
func qaDeleteAttachmentRows(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	ft := qaFilesFor(tx)
	for rows.Next() {
		var key *string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		if key != nil {
			ft.dropAfterCommit(*key)
		}
	}
	return rows.Err()
}
