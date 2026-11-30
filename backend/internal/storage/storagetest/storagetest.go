// Package storagetest — S3-хранилище для интеграционных тестов (локальный MinIO).
//
// Читает ТОЛЬКО HUBTENDER_TEST_S3_* (не S3_*), чтобы тесты никогда не подхватили
// боевые ключи; эндпоинт обязан быть локальным.
package storagetest

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/su10/hubtender/backend/internal/storage"
)

const (
	envEndpoint = "HUBTENDER_TEST_S3_ENDPOINT"
	envBucket   = "HUBTENDER_TEST_S3_BUCKET"
	envAccess   = "HUBTENDER_TEST_S3_ACCESS_KEY"
	envSecret   = "HUBTENDER_TEST_S3_SECRET_KEY"
	testPrefix  = "hubtender-test/"
)

// MinIO возвращает хранилище на локальном MinIO; без HUBTENDER_TEST_S3_* тест пропускается.
func MinIO(t *testing.T) *storage.Storage {
	t.Helper()
	st := MinIOOrNil(t)
	if st == nil {
		t.Skipf("%s не задан — тест S3 пропущен", envEndpoint)
	}
	return st
}

// MinIOOrNil — как MinIO, но без HUBTENDER_TEST_S3_* возвращает nil (режим bytea).
func MinIOOrNil(t *testing.T) *storage.Storage {
	t.Helper()
	endpoint := os.Getenv(envEndpoint)
	if endpoint == "" {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatalf("%s: разрешён только локальный эндпоинт (защита от боевого S3)", envEndpoint)
	}
	bucket := strings.TrimSpace(os.Getenv(envBucket))
	if bucket == "" {
		bucket = "hubtender-test"
	}
	cfg := storage.Config{
		Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, PathStyle: true,
		AccessKey: os.Getenv(envAccess), SecretKey: os.Getenv(envSecret), Prefix: testPrefix,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := storage.NewS3Store(ctx, cfg)
	if err != nil {
		t.Fatalf("клиент S3: %v", err)
	}
	if err := st.EnsureBucket(ctx); err != nil {
		t.Fatalf("бакет MinIO: %v", err)
	}
	return storage.New(st, cfg.Prefix)
}
