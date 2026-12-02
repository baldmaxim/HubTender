package repository

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/storage"
)

// PostgreSQL integration test «КП тендера» (миграция 2026_12_tender_kp_files.sql).
// COMPILED + SKIPPED without HUBTENDER_TEST_DATABASE_URL:
//
//	HUBTENDER_TEST_DATABASE_URL='postgres://…/hubtender_test?sslmode=disable' \
//	  go test ./internal/repository/ -run TenderKP -v

// kpMemStore — in-memory FileStore.
type kpMemStore struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *kpMemStore) Put(_ context.Context, key, _ string, r io.Reader, _ int64) error {
	b, err := io.ReadAll(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = b
	return err
}

func (s *kpMemStore) Get(_ context.Context, key string) (io.ReadCloser, int64, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[key]
	if !ok {
		return nil, 0, "", storage.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), "", nil
}

func (s *kpMemStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
	return nil
}
func (s *kpMemStore) Ping(context.Context) error { return nil }

func (s *kpMemStore) has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.m[key]
	return ok
}

const kpTestTender = "ITEST-KP-1"

func cleanKPTest(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	del := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM public.tender_kp_files WHERE tender_number LIKE 'ITEST-KP-%'`)
	}
	del()
	t.Cleanup(del)
}

func TestTenderKPFilesFlow(t *testing.T) {
	pool := newTestPool(t)
	cleanKPTest(t, pool)
	ctx := context.Background()
	mem := &kpMemStore{m: map[string][]byte{}}
	repo := NewTenderKPRepo(pool)
	repo.SetFileStore(storage.New(mem, ""))

	mod := time.Date(2026, 11, 19, 5, 59, 28, 0, time.UTC)
	mk := func(folder, name, origin, createdBy string) (*KPFile, string) {
		t.Helper()
		key := "k/" + folder + "/" + name
		mem.m[key] = []byte("data-" + name)
		in := KPFileInput{TenderNumber: kpTestTender, Folder: folder, FileName: name, Mime: "application/pdf",
			SizeBytes: int64(len("data-" + name)), SHA256: "sha-" + name, StorageKey: key, Origin: origin, CreatedBy: createdBy}
		if origin == "gdrive" {
			in.SourcePath = `G:\x\` + name
			in.SourceModifiedAt = &mod
		}
		f, err := repo.Create(ctx, in)
		if err != nil {
			t.Fatalf("Create %s/%s: %v", folder, name, err)
		}
		return f, key
	}

	var userID string
	_ = pool.QueryRow(ctx, `SELECT id::text FROM public.users LIMIT 1`).Scan(&userID)

	mk("", "b.pdf", "portal", userID)
	mk("Механика", "Б.pdf", "gdrive", "")
	mk("Механика", "а.pdf", "gdrive", "")
	f, key := mk("A/x", "z.pdf", "portal", "")

	list, err := repo.List(ctx, kpTestTender)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, x := range list {
		order = append(order, x.Folder+"|"+x.FileName)
	}
	want := []string{"|b.pdf", "A/x|z.pdf", "Механика|а.pdf", "Механика|Б.pdf"}
	if len(order) != len(want) {
		t.Fatalf("list %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("порядок %v, want %v", order, want)
		}
	}
	for _, x := range list {
		if x.Origin == "gdrive" {
			if x.CreatedBy != nil || x.CreatedByName != nil || x.SourceModifiedAt == nil || !x.SourceModifiedAt.Equal(mod) {
				t.Errorf("gdrive-файл: автор/дата: %+v", x)
			}
			if x.SourceModifiedAt.Location() != time.UTC {
				t.Errorf("source_modified_at должен быть в UTC")
			}
		}
	}
	if other, _ := repo.List(ctx, "ITEST-KP-2"); len(other) != 0 {
		t.Errorf("чужой тендер вернул %d файлов", len(other))
	}

	// Дубль без учёта регистра в том же разделе — ErrKPFileExists; в другом разделе можно.
	if ok, _ := repo.Exists(ctx, kpTestTender, "Механика", "БУ.PDF"); ok {
		t.Errorf("БУ.PDF не должен существовать")
	}
	if ok, err := repo.Exists(ctx, kpTestTender, "Механика", "А.PDF"); err != nil || !ok {
		t.Errorf("Exists без учёта регистра: ok=%v err=%v", ok, err)
	}
	if _, err := repo.Create(ctx, KPFileInput{TenderNumber: " " + kpTestTender + " ", Folder: "Механика", FileName: "А.PDF",
		Mime: "x/y", SizeBytes: 1, SHA256: "s", StorageKey: "k2", Origin: "portal"}); !errors.Is(err, ErrKPFileExists) {
		t.Errorf("дубль: ожидалась ErrKPFileExists, получено %v", err)
	}
	if _, err := repo.Create(ctx, KPFileInput{TenderNumber: kpTestTender, Folder: "Другой", FileName: "А.PDF",
		Mime: "x/y", SizeBytes: 1, SHA256: "s", StorageKey: "k3", Origin: "portal"}); err != nil {
		t.Errorf("тот же файл в другом разделе допустим: %v", err)
	}

	// Get: свой тендер — тело из хранилища; чужой номер и мусорный id — nil.
	got, err := repo.Get(ctx, kpTestTender, f.ID)
	if err != nil || got == nil || got.Open == nil {
		t.Fatalf("Get: %v %+v", err, got)
	}
	rc, size, err := got.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(body) != "data-z.pdf" || size != int64(len(body)) || got.SHA256 != "sha-z.pdf" {
		t.Errorf("тело %q size %d sha %q", body, size, got.SHA256)
	}
	if g, _ := repo.Get(ctx, "ITEST-KP-2", f.ID); g != nil {
		t.Errorf("Get по чужому тендеру должен вернуть nil")
	}
	if g, err := repo.Get(ctx, kpTestTender, "not-a-uuid"); g != nil || err != nil {
		t.Errorf("Get(мусор) = %v, %v", g, err)
	}

	// Delete: отказ authorize не трогает ни строку, ни объект; успех удаляет оба.
	deny := errors.New("deny")
	found, err := repo.Delete(ctx, kpTestTender, f.ID, func(KPFile) error { return deny })
	if !found || !errors.Is(err, deny) || !mem.has(key) {
		t.Fatalf("отказ: found=%v err=%v объект=%v", found, err, mem.has(key))
	}
	found, err = repo.Delete(ctx, kpTestTender, f.ID, func(x KPFile) error {
		if x.ID != f.ID || x.Origin != "portal" {
			t.Errorf("authorize получил %+v", x)
		}
		return nil
	})
	if !found || err != nil {
		t.Fatalf("Delete: found=%v err=%v", found, err)
	}
	if mem.has(key) {
		t.Errorf("объект S3 должен быть удалён")
	}
	if g, _ := repo.Get(ctx, kpTestTender, f.ID); g != nil {
		t.Errorf("строка должна быть удалена")
	}
	if found, err := repo.Delete(ctx, kpTestTender, f.ID, func(KPFile) error { return nil }); found || err != nil {
		t.Errorf("повторное удаление: found=%v err=%v", found, err)
	}
}
