package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/internal/storage/storagetest"
)

// Интеграционный тест S3Store на локальном MinIO (HUBTENDER_TEST_S3_*); иначе пропускается.
func TestStorageS3PutGetDelete(t *testing.T) {
	st := storagetest.MinIO(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := st.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	data := bytes.Repeat([]byte("файл-"), 5000)
	key, err := st.PutBytes(ctx, storage.AreaQAAttachments, "t-1", "a.pdf", "application/pdf", data)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	body, size, ct, err := st.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	got, _ := io.ReadAll(body)
	_ = body.Close()
	if !bytes.Equal(got, data) || size != int64(len(data)) || ct != "application/pdf" {
		t.Fatalf("Get: size=%d ct=%q equal=%v", size, ct, bytes.Equal(got, data))
	}
	if err := st.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := st.Delete(ctx, key); err != nil {
		t.Fatalf("повторный Delete должен быть идемпотентным: %v", err)
	}
	if _, _, _, err := st.Get(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get после Delete: %v", err)
	}
}
