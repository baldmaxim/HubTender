package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/storage"
)

// Прогон переноса (--apply) на локальной тестовой БД и in-memory хранилище.
// Без HUBTENDER_TEST_DATABASE_URL пропускается.

type memStore struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memStore) Put(_ context.Context, key, _ string, r io.Reader, _ int64) error {
	b, err := io.ReadAll(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = b
	return err
}
func (s *memStore) Get(context.Context, string) (io.ReadCloser, int64, string, error) {
	return nil, 0, "", storage.ErrNotFound
}
func (s *memStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
	return nil
}
func (s *memStore) Ping(context.Context) error { return nil }
func (s *memStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("HUBTENDER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HUBTENDER_TEST_DATABASE_URL не задан — тест переноса пропущен")
	}
	name := dsn
	if i := strings.IndexByte(name, '?'); i >= 0 {
		name = name[:i]
	}
	if !strings.Contains(strings.ToLower(name[strings.LastIndexByte(name, '/')+1:]), "test") {
		t.Fatal("имя тестовой БД должно содержать «test»")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestImportFileAndRun(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	const number = "ITEST-KPI-1"
	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.tender_kp_files WHERE tender_number = $1`, number)
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenders WHERE tender_number = $1`, number)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `INSERT INTO public.tenders (title, client_name, tender_number, version) VALUES ('ITEST KP import', 'c', $1, 1)`, number); err != nil {
		t.Fatal(err)
	}

	// Архив: Реестр + два файла (stored).
	good := []byte("содержимое КП")
	sum := sha256.Sum256(good)
	goodSHA := hex.EncodeToString(sum[:])
	dir := t.TempDir()
	zp := filepath.Join(dir, "kp.zip")
	zf, _ := os.Create(zp)
	zw := zip.NewWriter(zf)
	for name, data := range map[string][]byte{
		"В работе/" + number + ". Т/002 Папка для загрузки КП/Раздел/КП.pdf":  good,
		"В работе/" + number + ". Т/002 Папка для загрузки КП/Раздел/bad.pdf": []byte("другое"),
	} {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	_ = zf.Close()
	zr, err := zip.OpenReader(zp)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close() //nolint:errcheck
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}

	mem := &memStore{m: map[string][]byte{}}
	repo := repository.NewTenderKPRepo(pool)
	repo.SetFileStore(storage.New(mem, ""))
	mod := time.Date(2026, 11, 19, 5, 59, 28, 0, time.UTC)
	mkItem := func(file, sha string) item {
		p := "В работе/" + number + ". Т/002 Папка для загрузки КП/Раздел/" + file
		return item{Number: number, Folder: "Раздел", FileName: file, Row: regRow{
			Status: "В работе", Tender: number + ". Т", KPFolder: "002 Папка для загрузки КП", ArchivePath: p,
			SourcePath: `G:\Мой диск\` + file, SHA256: sha, Modified: &mod,
		}}
	}
	r := &runner{repo: repo, qa: repository.NewTenderQARepo(pool), entries: entries, apply: true, stats: map[string]*tenderStat{}}

	okItem := mkItem("КП.pdf", goodSHA)
	okItem.Row.Size = int64(len(good))
	if err := r.importFile(ctx, okItem); err != nil {
		t.Fatalf("importFile: %v", err)
	}
	if mem.count() != 1 {
		t.Fatalf("в хранилище %d объектов", mem.count())
	}
	files, _ := repo.List(ctx, number)
	if len(files) != 1 || files[0].Origin != "gdrive" || files[0].CreatedBy != nil || files[0].SHA256 != goodSHA ||
		files[0].SizeBytes != int64(len(good)) || files[0].Mime != "application/pdf" ||
		files[0].SourceModifiedAt == nil || !files[0].SourceModifiedAt.Equal(mod) {
		t.Fatalf("строка: %+v", files)
	}
	var srcPath string
	_ = pool.QueryRow(ctx, `SELECT source_path FROM public.tender_kp_files WHERE tender_number = $1`, number).Scan(&srcPath)
	if srcPath != `G:\Мой диск\КП.pdf` {
		t.Errorf("source_path %q", srcPath)
	}

	// Повтор: вставка падает по уникальному индексу → объект удалён, ErrKPFileExists.
	if err := r.importFile(ctx, okItem); err == nil || err != repository.ErrKPFileExists {
		t.Fatalf("повтор: %v", err)
	}
	if mem.count() != 1 {
		t.Errorf("после дубля в хранилище %d объектов (объект не удалён)", mem.count())
	}
	// Несовпадение sha — до заливки.
	bad := mkItem("bad.pdf", goodSHA)
	bad.Row.Size = int64(len("другое"))
	if err := r.importFile(ctx, bad); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("ожидалась ошибка sha256: %v", err)
	}
	if mem.count() != 1 {
		t.Errorf("при ошибке sha объект не должен заливаться")
	}

	// run: тендер есть → дубль считается «уже есть»; неизвестный номер → Missing; ошибка файла не прерывает.
	other := okItem
	other.Number = "ITEST-KPI-NOPE"
	r.run(ctx, []item{okItem, bad, other})
	if st := r.stats[number]; st == nil || st.Present != 1 || st.Failed != 1 || st.Files != 2 {
		t.Fatalf("статистика %+v", r.stats[number])
	}
	if !r.stats["ITEST-KPI-NOPE"].Missing {
		t.Errorf("неизвестный тендер должен быть помечен Missing")
	}
}
