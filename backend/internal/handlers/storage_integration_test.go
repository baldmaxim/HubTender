package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/middleware"
	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/internal/storage"
	"github.com/su10/hubtender/backend/internal/storage/storagetest"
)

// Интеграционные тесты файлов в S3 (MinIO) и обратной совместимости с bytea.
// Нужны HUBTENDER_TEST_DATABASE_URL и (для S3-вариантов) HUBTENDER_TEST_S3_*.

func storageObjectExists(t *testing.T, st *storage.Storage, key string) bool {
	t.Helper()
	body, _, _, err := st.Get(context.Background(), key)
	if errors.Is(err, storage.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("проверка объекта %q: %v", key, err)
	}
	_ = body.Close()
	return true
}

// qaAttachmentRow читает, где лежит вложение: bytea или S3.
func (f *qaFixture) qaAttachmentRow(id string) (hasContent bool, key *string) {
	f.t.Helper()
	if err := f.pool.QueryRow(context.Background(),
		`SELECT content IS NOT NULL, storage_key FROM public.tender_qa_attachments WHERE id = $1::uuid`, id).Scan(&hasContent, &key); err != nil {
		f.t.Fatalf("строка вложения: %v", err)
	}
	return hasContent, key
}

func testQAAttachmentRoundTrip(t *testing.T, files *storage.Storage) {
	f := newQAFixtureWithStore(t, files)
	q := f.createQuestion(f.alice, f.number, "Вопрос с файлом", nil)
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), bytes.Repeat([]byte{7}, 4096)...)

	resp := f.upload(f.alice, f.number, "question", q.ID, "скан.png", png, false)
	resp.want(t, http.StatusCreated)
	var meta repository.QAAttachmentMeta
	resp.data(t, &meta)

	hasContent, key := f.qaAttachmentRow(meta.ID)
	if files.Enabled() {
		if hasContent || key == nil {
			t.Fatalf("с S3 байты не должны лежать в БД: content=%v key=%v", hasContent, key)
		}
		if !strings.HasPrefix(*key, "hubtender-test/qa-attachments/"+f.number+"/") || !strings.HasSuffix(*key, ".png") {
			t.Fatalf("ключ объекта: %q", *key)
		}
		if !storageObjectExists(t, files, *key) {
			t.Fatal("объекта нет в S3 после загрузки")
		}
	} else if !hasContent || key != nil {
		t.Fatalf("без S3 байты обязаны остаться в БД: content=%v key=%v", hasContent, key)
	}

	dl := f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+meta.ID+"?disposition=inline", nil)
	dl.want(t, http.StatusOK)
	if !bytes.Equal(dl.Body.Bytes(), png) || dl.Header().Get("Content-Type") != "image/png" ||
		dl.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "inline;") ||
		dl.Header().Get("Content-Length") != strconv.Itoa(len(png)) {
		t.Fatalf("скачивание: len=%d headers=%v", dl.Body.Len(), dl.Header())
	}
	f.doWithHeader(f.bob, f.base(f.number)+"/attachments/"+meta.ID, "If-None-Match", dl.Header().Get("ETag")).want(t, http.StatusNotModified)

	f.do(f.alice, http.MethodDelete, f.base(f.number)+"/attachments/"+meta.ID, nil).want(t, http.StatusNoContent)
	if key != nil && storageObjectExists(t, files, *key) {
		t.Fatal("объект остался в S3 после удаления вложения")
	}
	f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+meta.ID, nil).want(t, http.StatusNotFound)
}

func TestStorageQAAttachmentS3(t *testing.T)       { testQAAttachmentRoundTrip(t, storagetest.MinIO(t)) }
func TestStorageQAAttachmentFallback(t *testing.T) { testQAAttachmentRoundTrip(t, nil) }

// Строка с storage_key при выключенном S3 — понятный 502, а не пустой файл или 500.
func TestStorageQAAttachmentS3DisabledAfterUpload(t *testing.T) {
	files := storagetest.MinIO(t)
	f := newQAFixtureWithStore(t, files)
	q := f.createQuestion(f.alice, f.number, "Вопрос", nil)
	resp := f.upload(f.alice, f.number, "question", q.ID, "a.txt", []byte("hello"), false)
	resp.want(t, http.StatusCreated)
	var meta repository.QAAttachmentMeta
	resp.data(t, &meta)

	repo := repository.NewTenderQARepo(f.pool) // без SetFileStore
	got, err := repo.GetAttachment(context.Background(), f.number, meta.ID)
	if err != nil || got == nil || got.Open == nil {
		t.Fatalf("GetAttachment: %v %+v", err, got)
	}
	if _, _, err := got.Open(context.Background()); !errors.Is(err, storage.ErrUnavailable) {
		t.Fatalf("ожидался ErrUnavailable, получено %v", err)
	}
}

// Сбой S3 при загрузке: 502 с кодом STORAGE_UNAVAILABLE, строка в БД не создана.
func TestStorageQAAttachmentS3FailureIs502(t *testing.T) {
	f := newQAFixtureWithStore(t, storage.New(failingStore{}, "x"))
	q := f.createQuestion(f.alice, f.number, "Вопрос", nil)
	resp := f.upload(f.alice, f.number, "question", q.ID, "a.txt", []byte("hello"), false)
	resp.want(t, http.StatusBadGateway)
	if resp.code(t) != "STORAGE_UNAVAILABLE" {
		t.Fatalf("код ошибки: %s", resp.Body.String())
	}
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1`, f.number)
	if n != 0 {
		t.Fatalf("вложений в БД: %d, ожидалось 0 (молчаливый откат в БД запрещён)", n)
	}
}

// failingStore — хранилище, которое всегда недоступно.
type failingStore struct{}

func (failingStore) Put(context.Context, string, string, io.Reader, int64) error {
	return fmt.Errorf("%w: boom", storage.ErrUnavailable)
}
func (failingStore) Get(context.Context, string) (io.ReadCloser, int64, string, error) {
	return nil, 0, "", fmt.Errorf("%w: boom", storage.ErrUnavailable)
}
func (failingStore) Delete(context.Context, string) error { return nil }
func (failingStore) Ping(context.Context) error           { return nil }

// ---- документы и фото объектов ----

type objectFilesStand struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	files  *storage.Storage
	repo   *repository.ConstructionObjectsRepo
	objID  string
}

func newObjectFilesStand(t *testing.T, files *storage.Storage) *objectFilesStand {
	t.Helper()
	pool := qaITPool(t)
	docs := repository.NewConstructionObjectDocumentsRepo(pool)
	docs.SetFileStore(files)
	photos := repository.NewConstructionObjectPhotosRepo(pool)
	photos.SetFileStore(files)
	objs := repository.NewConstructionObjectsRepo(pool)
	objs.SetFileStore(files)

	var objID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO public.construction_objects (name, address) VALUES ('Тест S3', 'адрес') RETURNING id::text`).Scan(&objID); err != nil {
		t.Fatalf("объект: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM public.construction_objects WHERE id = $1::uuid`, objID)
	})

	dh := NewConstructionObjectDocumentsHandler(services.NewConstructionObjectDocumentsService(docs))
	ph := NewConstructionObjectPhotosHandler(services.NewConstructionObjectPhotosService(photos))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := context.WithValue(req.Context(), middleware.CtxUser, &middleware.AuthUser{ID: "00000000-0000-0000-0000-0000000000aa"})
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	r.Post("/api/v1/construction-objects/{id}/documents", dh.Create)
	r.Get("/api/v1/construction-object-documents/{docId}/file", dh.File)
	r.Delete("/api/v1/construction-object-documents/{docId}", dh.Delete)
	r.Post("/api/v1/construction-objects/{id}/photos", ph.Create)
	r.Get("/api/v1/construction-object-photos/{photoId}/image", ph.Image)
	r.Delete("/api/v1/construction-object-photos/{photoId}", ph.Delete)
	return &objectFilesStand{t: t, pool: pool, router: r, files: files, repo: objs, objID: objID}
}

func (s *objectFilesStand) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec
}

func (s *objectFilesStand) postForm(path string, parts map[string][]byte, fields map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range parts {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="`+name+`"; filename="`+name+`.bin"`)
		w, _ := mw.CreatePart(h)
		_, _ = w.Write(data)
	}
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return s.serve(req)
}

func (s *objectFilesStand) get(path string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	return s.serve(req)
}

func idFromData(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Data.ID == "" {
		t.Fatalf("нет id в ответе: %v %s", err, rec.Body.String())
	}
	return env.Data.ID
}

func testObjectDocumentRoundTrip(t *testing.T, files *storage.Storage) {
	s := newObjectFilesStand(t, files)
	doc := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{3}, 8192)...)
	rec := s.postForm("/api/v1/construction-objects/"+s.objID+"/documents", map[string][]byte{"file": doc}, map[string]string{"title": "Разрешение"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("создание: %d %s", rec.Code, rec.Body.String())
	}
	id := idFromData(t, rec)

	var hasContent bool
	var key *string
	if err := s.pool.QueryRow(context.Background(),
		`SELECT content IS NOT NULL, storage_key FROM public.construction_object_documents WHERE id = $1::uuid`, id).Scan(&hasContent, &key); err != nil {
		t.Fatal(err)
	}
	if files.Enabled() {
		if hasContent || key == nil || !strings.HasPrefix(*key, "hubtender-test/object-documents/"+s.objID+"/") || !storageObjectExists(t, files, *key) {
			t.Fatalf("документ должен лежать в S3: content=%v key=%v", hasContent, key)
		}
	} else if !hasContent || key != nil {
		t.Fatalf("без S3 документ в bytea: content=%v key=%v", hasContent, key)
	}

	dl := s.get("/api/v1/construction-object-documents/" + id + "/file")
	if dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), doc) || dl.Header().Get("Content-Type") != "application/pdf" ||
		dl.Header().Get("X-Content-Type-Options") != "nosniff" || dl.Header().Get("ETag") == "" ||
		!strings.HasPrefix(dl.Header().Get("Content-Disposition"), "inline;") {
		t.Fatalf("скачивание: %d len=%d %v", dl.Code, dl.Body.Len(), dl.Header())
	}
	if nm := s.get("/api/v1/construction-object-documents/"+id+"/file", "If-None-Match", dl.Header().Get("ETag")); nm.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match: %d", nm.Code)
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/v1/construction-object-documents/"+id, nil)
	if rec := s.serve(del); rec.Code != http.StatusNoContent {
		t.Fatalf("удаление: %d %s", rec.Code, rec.Body.String())
	}
	if key != nil && storageObjectExists(t, files, *key) {
		t.Fatal("объект остался в S3 после удаления документа")
	}
	if nf := s.get("/api/v1/construction-object-documents/" + id + "/file"); nf.Code != http.StatusNotFound {
		t.Fatalf("после удаления: %d", nf.Code)
	}
}

func TestStorageObjectDocumentS3(t *testing.T)       { testObjectDocumentRoundTrip(t, storagetest.MinIO(t)) }
func TestStorageObjectDocumentFallback(t *testing.T) { testObjectDocumentRoundTrip(t, nil) }

func testObjectPhotoRoundTrip(t *testing.T, files *storage.Storage) {
	s := newObjectFilesStand(t, files)
	full := append(append([]byte{}, testJPEG...), bytes.Repeat([]byte{9}, 2048)...)
	thumb := append(append([]byte{}, testJPEG...), bytes.Repeat([]byte{5}, 128)...)
	rec := s.postForm("/api/v1/construction-objects/"+s.objID+"/photos",
		map[string][]byte{"file": full, "thumb": thumb}, map[string]string{"width": "800", "height": "600", "caption": "Фасад"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("создание: %d %s", rec.Code, rec.Body.String())
	}
	id := idFromData(t, rec)

	var hasContent, hasThumb bool
	var key, thumbKey *string
	if err := s.pool.QueryRow(context.Background(),
		`SELECT content IS NOT NULL, thumb IS NOT NULL, storage_key, thumb_storage_key FROM public.construction_object_photos WHERE id = $1::uuid`, id).
		Scan(&hasContent, &hasThumb, &key, &thumbKey); err != nil {
		t.Fatal(err)
	}
	if files.Enabled() {
		if hasContent || hasThumb || key == nil || thumbKey == nil || !storageObjectExists(t, files, *key) || !storageObjectExists(t, files, *thumbKey) ||
			!strings.Contains(*thumbKey, "/object-photo-thumbs/") {
			t.Fatalf("фото и миниатюра должны лежать в S3: %v %v %v %v", hasContent, hasThumb, key, thumbKey)
		}
	} else if !hasContent || !hasThumb || key != nil || thumbKey != nil {
		t.Fatalf("без S3 фото в bytea: %v %v %v %v", hasContent, hasThumb, key, thumbKey)
	}

	if dl := s.get("/api/v1/construction-object-photos/" + id + "/image?size=full"); dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), full) ||
		dl.Header().Get("Content-Type") != "image/jpeg" || dl.Header().Get("ETag") != `"`+id+`"` {
		t.Fatalf("full: %d len=%d %v", dl.Code, dl.Body.Len(), dl.Header())
	}
	if dl := s.get("/api/v1/construction-object-photos/" + id + "/image?size=thumb"); dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), thumb) ||
		dl.Header().Get("ETag") != `"`+id+`-thumb"` {
		t.Fatalf("thumb: %d len=%d %v", dl.Code, dl.Body.Len(), dl.Header())
	}

	// Удаление объекта каскадом снимает и объекты S3.
	if err := s.repo.Delete(context.Background(), s.objID); err != nil {
		t.Fatalf("удаление объекта: %v", err)
	}
	for _, k := range []*string{key, thumbKey} {
		if k != nil && storageObjectExists(t, files, *k) {
			t.Fatalf("объект %q остался в S3 после удаления объекта", *k)
		}
	}
}

func TestStorageObjectPhotoS3(t *testing.T)       { testObjectPhotoRoundTrip(t, storagetest.MinIO(t)) }
func TestStorageObjectPhotoFallback(t *testing.T) { testObjectPhotoRoundTrip(t, nil) }
