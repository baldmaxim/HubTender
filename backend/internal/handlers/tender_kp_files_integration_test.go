package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/middleware"
	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/internal/storage"
)

// «КП тендера» через HTTP на локальной тестовой БД (миграция 2026_12_tender_kp_files.sql).
// Без HUBTENDER_TEST_DATABASE_URL пропускается. Файлы — в памяти.

// kpTestBaseURL — AppBaseURL в тестах (с хвостовым / — сервис его обрезает).
const kpTestBaseURL = "https://portal.test/"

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
func (s *kpMemStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

type kpFixture struct {
	*qaFixture
	mem    *kpMemStore
	router http.Handler
	repo   *repository.TenderKPRepo
}

func kpRouter(qa *qaFixture, files *storage.Storage) (http.Handler, *repository.TenderKPRepo) {
	qaRepo := repository.NewTenderQARepo(qa.pool)
	kpRepo := repository.NewTenderKPRepo(qa.pool)
	kpRepo.SetFileStore(files)
	h := NewTenderKPHandler(services.NewTenderKPService(services.NewTenderQAService(qaRepo), kpRepo).WithBaseURL(kpTestBaseURL))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if uid := req.Header.Get("X-Test-User"); uid != "" {
				u := &middleware.AuthUser{ID: uid}
				if req.Header.Get("X-Test-Delegated") != "" {
					u.ClientID, u.Scopes = "mcp-client", []string{"tenders:read"}
				}
				req = req.WithContext(context.WithValue(req.Context(), middleware.CtxUser, u))
			}
			next.ServeHTTP(w, req)
		})
	})
	h.Register(r)
	h.RegisterPublic(r)
	return r, kpRepo
}

func newKPFixture(t *testing.T) *kpFixture {
	t.Helper()
	mem := &kpMemStore{m: map[string][]byte{}}
	files := storage.New(mem, "")
	qa := newQAFixtureWithStore(t, files)
	router, repo := kpRouter(qa, files)
	t.Cleanup(func() {
		_, _ = qa.pool.Exec(context.Background(), `DELETE FROM public.tender_kp_files WHERE tender_number = $1`, qa.number)
	})
	return &kpFixture{qaFixture: qa, mem: mem, router: router, repo: repo}
}

func (f *kpFixture) base() string { return "/api/v1/tender-kp/" + url.PathEscape(f.number) + "/files" }

func (f *kpFixture) send(router http.Handler, user, method, path string, body io.Reader, ct string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// multipartBody собирает тело: сначала folder, затем file (если name != "").
func kpBody(folder, name, partCT string, data []byte, fileFirst bool) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	writeFile := func() {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
		if partCT != "" {
			h.Set("Content-Type", partCT)
		}
		fw, _ := mw.CreatePart(h)
		_, _ = fw.Write(data)
	}
	if fileFirst {
		writeFile()
	}
	_ = mw.WriteField("folder", folder)
	if !fileFirst && name != "" {
		writeFile()
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func (f *kpFixture) upload(user, folder, name, partCT string, data []byte) *httptest.ResponseRecorder {
	body, ct := kpBody(folder, name, partCT, data, false)
	return f.send(f.router, user, http.MethodPost, f.base(), body, ct)
}

func kpWant(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("статус %d, ожидался %d: %s", rec.Code, status, rec.Body.String())
	}
}

func kpCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct {
		Code  string `json:"code"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Code != b.Error.Code {
		t.Fatalf("тело ошибки: %v %s", err, rec.Body.String())
	}
	return b.Code
}

type kpFileJSON struct {
	ID            string  `json:"id"`
	Folder        string  `json:"folder"`
	FileName      string  `json:"file_name"`
	Mime          string  `json:"mime"`
	SizeBytes     int64   `json:"size_bytes"`
	SHA256        string  `json:"sha256"`
	Origin        string  `json:"origin"`
	CreatedByName *string `json:"created_by_name"`
	CanDelete     bool    `json:"can_delete"`
}

func (f *kpFixture) list(user string) (bool, []kpFileJSON) {
	f.t.Helper()
	rec := f.send(f.router, user, http.MethodGet, f.base(), nil, "")
	kpWant(f.t, rec, http.StatusOK)
	var out struct {
		CanUpload bool         `json:"can_upload"`
		Files     []kpFileJSON `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatalf("список: %v %s", err, rec.Body.String())
	}
	return out.CanUpload, out.Files
}

func TestTenderKPFlow(t *testing.T) {
	f := newKPFixture(t)
	data := []byte("%PDF-1.4 тест")

	// Загрузка: голый JSON контракта, раздел нормализуется, тип — из части.
	rec := f.upload(f.alice, " Механика \\ ЛСР/ ", "КП ООО Х.pdf", "application/pdf", data)
	kpWant(t, rec, http.StatusCreated)
	var created kpFileJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Folder != "Механика/ЛСР" || created.FileName != "КП ООО Х.pdf" || created.Mime != "application/pdf" ||
		created.SizeBytes != int64(len(data)) || created.Origin != "portal" || len(created.SHA256) != 64 ||
		created.CreatedByName == nil || *created.CreatedByName != "QA Алиса" || !created.CanDelete {
		t.Fatalf("ответ загрузки: %+v", created)
	}
	if f.mem.count() != 1 {
		t.Fatalf("в хранилище %d объектов, ожидался 1", f.mem.count())
	}

	// Дубль без учёта регистра — 409 kp_file_exists, лишний объект не создан.
	rec = f.upload(f.bob, "Механика/ЛСР", "кп ооо х.PDF", "application/pdf", data)
	kpWant(t, rec, http.StatusConflict)
	if c := kpCode(t, rec); c != "kp_file_exists" {
		t.Errorf("код %q", c)
	}
	if f.mem.count() != 1 {
		t.Errorf("после дубля в хранилище %d объектов", f.mem.count())
	}
	// Тот же файл в корне и тип по расширению (части без Content-Type).
	kpWant(t, f.upload(f.bob, "", "КП ООО Х.pdf", "", data), http.StatusCreated)
	kpWant(t, f.upload(f.bob, "Электрика", "расчёт.xlsx", "application/octet-stream", []byte("x")), http.StatusCreated)

	// Файл с Google Диска (created_by NULL).
	gd, err := f.repo.Create(context.Background(), repository.KPFileInput{TenderNumber: f.number, Folder: "Из Диска", FileName: "d.pdf",
		Mime: "application/pdf", SizeBytes: 1, SHA256: strings.Repeat("a", 64), StorageKey: "gd/key", Origin: "gdrive"})
	if err != nil {
		t.Fatal(err)
	}
	f.mem.m["gd/key"] = []byte("g")

	// Список: сортировка folder → lower(name); права удаления по ролям.
	canUp, files := f.list(f.bob)
	if !canUp || len(files) != 4 {
		t.Fatalf("can_upload=%v файлов=%d", canUp, len(files))
	}
	var order []string
	for _, x := range files {
		order = append(order, x.Folder+"|"+x.FileName)
	}
	wantOrder := "|КП ООО Х.pdf,Из Диска|d.pdf,Механика/ЛСР|КП ООО Х.pdf,Электрика|расчёт.xlsx"
	if strings.Join(order, ",") != wantOrder {
		t.Fatalf("порядок %v", order)
	}
	for _, x := range files {
		wantDel := x.Folder == "" || x.Folder == "Электрика" // файлы Боба
		if x.CanDelete != wantDel {
			t.Errorf("bob: can_delete(%s)=%v, ожидалось %v", x.Folder, x.CanDelete, wantDel)
		}
		if x.FileName == "расчёт.xlsx" && x.Mime != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
			t.Errorf("тип по расширению: %q", x.Mime)
		}
	}
	_, coordFiles := f.list(f.coord)
	for _, x := range coordFiles {
		if !x.CanDelete {
			t.Errorf("координатор должен удалять всё: %+v", x)
		}
	}

	// Скачивание: attachment по умолчанию, inline только для pdf/картинок, ETag/304.
	dl := f.send(f.router, f.bob, http.MethodGet, f.base()+"/"+created.ID, nil, "")
	kpWant(t, dl, http.StatusOK)
	if dl.Body.String() != string(data) || !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment;") ||
		!strings.Contains(dl.Header().Get("Content-Disposition"), "filename*=UTF-8''") ||
		dl.Header().Get("ETag") != `"`+created.SHA256+`"` || dl.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("скачивание: %v", dl.Header())
	}
	in := f.send(f.router, f.bob, http.MethodGet, f.base()+"/"+created.ID+"?inline=1", nil, "")
	if !strings.HasPrefix(in.Header().Get("Content-Disposition"), "inline;") || in.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("inline pdf: %v", in.Header())
	}
	if nm := f.send(f.router, f.bob, http.MethodGet, f.base()+"/"+created.ID, nil, "", "If-None-Match", dl.Header().Get("ETag")); nm.Code != http.StatusNotModified {
		t.Errorf("If-None-Match → %d", nm.Code)
	}
	for _, x := range files {
		if x.FileName == "расчёт.xlsx" {
			xl := f.send(f.router, f.bob, http.MethodGet, f.base()+"/"+x.ID+"?inline=1", nil, "")
			if !strings.HasPrefix(xl.Header().Get("Content-Disposition"), "attachment;") || xl.Header().Get("Content-Type") != "application/octet-stream" {
				t.Errorf("inline для xlsx должен игнорироваться: %v", xl.Header())
			}
		}
	}
	kpWant(t, f.send(f.router, f.bob, http.MethodGet, f.base()+"/"+strings.Repeat("0", 8)+"-0000-0000-0000-000000000000", nil, ""), http.StatusNotFound)
	kpWant(t, f.send(f.router, f.bob, http.MethodGet, f.base()+"/not-a-uuid", nil, ""), http.StatusNotFound)

	// Удаление: чужой файл — 403, свой — 204 (объект S3 удалён), перенесённый — только координатор.
	kpWant(t, f.send(f.router, f.bob, http.MethodDelete, f.base()+"/"+created.ID, nil, ""), http.StatusForbidden)
	kpWant(t, f.send(f.router, f.alice, http.MethodDelete, f.base()+"/"+gd.ID, nil, ""), http.StatusForbidden)
	before := f.mem.count()
	kpWant(t, f.send(f.router, f.alice, http.MethodDelete, f.base()+"/"+created.ID, nil, ""), http.StatusNoContent)
	if f.mem.count() != before-1 {
		t.Errorf("объект S3 не удалён: %d → %d", before, f.mem.count())
	}
	kpWant(t, f.send(f.router, f.coord, http.MethodDelete, f.base()+"/"+gd.ID, nil, ""), http.StatusNoContent)
	kpWant(t, f.send(f.router, f.coord, http.MethodDelete, f.base()+"/"+gd.ID, nil, ""), http.StatusNotFound)
	// После удаления имя свободно.
	kpWant(t, f.upload(f.alice, "Механика/ЛСР", "КП ООО Х.pdf", "application/pdf", data), http.StatusCreated)
}

func TestTenderKPAccessAndValidation(t *testing.T) {
	f := newKPFixture(t)
	data := []byte("x")

	// Доступ: не участник и токен MCP — 403; неизвестный тендер — 404; без входа — 401.
	kpWant(t, f.send(f.router, f.nobody, http.MethodGet, f.base(), nil, ""), http.StatusForbidden)
	body, ct := kpBody("", "a.pdf", "", data, false)
	kpWant(t, f.send(f.router, f.nobody, http.MethodPost, f.base(), body, ct), http.StatusForbidden)
	kpWant(t, f.send(f.router, f.alice, http.MethodGet, f.base(), nil, "", "X-Test-Delegated", "1"), http.StatusForbidden)
	kpWant(t, f.send(f.router, f.alice, http.MethodGet, "/api/v1/tender-kp/no-such-"+f.number+"/files", nil, ""), http.StatusNotFound)
	kpWant(t, f.send(f.router, "", http.MethodGet, f.base(), nil, ""), http.StatusUnauthorized)
	if f.mem.count() != 0 {
		t.Fatalf("отказы не должны класть объекты")
	}

	// Валидация: файл раньше folder, «..», пустой файл, нет файла, не multipart.
	b1, c1 := kpBody("", "a.pdf", "", data, true)
	rec := f.send(f.router, f.alice, http.MethodPost, f.base(), b1, c1)
	kpWant(t, rec, http.StatusBadRequest)
	kpWant(t, f.upload(f.alice, "a/../b", "a.pdf", "", data), http.StatusBadRequest)
	kpWant(t, f.upload(f.alice, "", "a.pdf", "", nil), http.StatusBadRequest)
	b2, c2 := kpBody("", "", "", nil, false)
	kpWant(t, f.send(f.router, f.alice, http.MethodPost, f.base(), b2, c2), http.StatusBadRequest)
	kpWant(t, f.send(f.router, f.alice, http.MethodPost, f.base(), strings.NewReader("{}"), "application/json"), http.StatusBadRequest)
	if f.mem.count() != 0 {
		t.Fatalf("невалидные запросы не должны класть объекты: %d", f.mem.count())
	}

	// S3 выключен — загрузка 503 (список работает).
	router, _ := kpRouter(f.qaFixture, nil)
	body, ct = kpBody("", "a.pdf", "", data, false)
	rec = f.send(router, f.alice, http.MethodPost, f.base(), body, ct)
	kpWant(t, rec, http.StatusServiceUnavailable)
	kpWant(t, f.send(router, f.alice, http.MethodGet, f.base(), nil, ""), http.StatusOK)
}

// TestTenderKPTooLarge: тело больше 300 МБ — 413, ничего не залито и не записано.
func TestTenderKPTooLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: проверка лимита 300 МБ пропущена")
	}
	f := newKPFixture(t)
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		_ = mw.WriteField("folder", "")
		fw, _ := mw.CreateFormFile("file", "big.bin")
		chunk := make([]byte, 1<<20)
		for i := 0; i < services.KPMaxFileBytes/len(chunk)+1; i++ {
			if _, err := fw.Write(chunk); err != nil {
				return
			}
		}
		_ = mw.Close()
		_ = pw.Close()
	}()
	rec := f.send(f.router, f.alice, http.MethodPost, f.base(), pr, mw.FormDataContentType())
	_ = pr.CloseWithError(io.ErrClosedPipe)
	kpWant(t, rec, http.StatusRequestEntityTooLarge)
	if f.mem.count() != 0 {
		t.Errorf("объектов в хранилище: %d", f.mem.count())
	}
	if _, files := f.list(f.alice); len(files) != 0 {
		t.Errorf("строк в БД: %d", len(files))
	}
}
