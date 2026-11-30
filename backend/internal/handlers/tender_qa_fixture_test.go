package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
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

// Интеграционные тесты «Вопросов и уточнений» против локальной БД
// (scripts/tender-qa/test-db.sh). Без HUBTENDER_TEST_DATABASE_URL пропускаются.
// Фикстуры (тендеры, пользователи) создаются самими тестами с уникальными
// номерами и удаляются в Cleanup — сид не нужен, чужие тесты не затрагиваются.
// QA привязан к номеру тендера без FK: данные по номеру чистятся в Cleanup явно.

const qaITEnv = "HUBTENDER_TEST_DATABASE_URL"

func qaITPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv(qaITEnv)
	if dsn == "" {
		t.Skipf("%s не задан — интеграционный тест пропущен", qaITEnv)
	}
	name := dsn
	if i := strings.IndexByte(name, '?'); i >= 0 {
		name = name[:i]
	}
	name = name[strings.LastIndexByte(name, '/')+1:]
	if !strings.Contains(strings.ToLower(name), "test") {
		t.Fatalf("%s: имя БД должно содержать «test» (защита от прода)", qaITEnv)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("подключение к тестовой БД: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("ping тестовой БД: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func qaITRand() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type qaFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	router   http.Handler
	number   string           // номер тендера: ключ QA (без версии)
	v1, v2   string           // две версии расчёта с этим номером
	other    string           // расчётный тендер с другим номером
	otherNum string           // его номер
	coord    string           // administrator, полный доступ
	alice    string           // engineer, /tenders
	bob      string           // engineer, /tenders
	nobody   string           // engineer без /tenders
	files    *storage.Storage // nil — файлы в bytea
}

func (f *qaFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("fixture exec: %v\n%s", err, sql)
	}
}

func (f *qaFixture) scan(dest any, sql string, args ...any) {
	f.t.Helper()
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(dest); err != nil {
		f.t.Fatalf("fixture query: %v\n%s", err, sql)
	}
}

func (f *qaFixture) newUser(role, name, pages string) string {
	var id string
	f.scan(&id, `SELECT gen_random_uuid()::text`)
	f.exec(`INSERT INTO public.roles (code, name) VALUES ($1, $1) ON CONFLICT (code) DO NOTHING`, role)
	f.exec(`INSERT INTO auth.users (id, email) VALUES ($1::uuid, $2)`, id, "qa-"+id+"@example.test")
	f.exec(`INSERT INTO public.users (id, full_name, email, access_status, role_code, allowed_pages)
		VALUES ($1::uuid, $2, $3, 'approved', $4, $5::jsonb)`, id, name, "qa-"+id+"@example.test", role, pages)
	f.t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.users WHERE id = $1::uuid`, id)
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM auth.users WHERE id = $1::uuid`, id)
	})
	return id
}

func (f *qaFixture) newTender(number string, version int, age string) string {
	var id string
	f.scan(&id, `INSERT INTO public.tenders (title, client_name, tender_number, version, created_at)
		VALUES ('ЖК Тест QA', 'Заказчик QA', $1, $2, now() - $3::interval) RETURNING id::text`, number, version, age)
	f.t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tenders WHERE id = $1::uuid`, id)
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_registry WHERE tender_number = $1`, number)
	})
	return id
}

// cleanupQA удаляет все данные QA по номеру (FK на tenders нет, каскада нет).
func (f *qaFixture) cleanupQA(number string) {
	f.t.Cleanup(func() {
		for _, tbl := range []string{"tender_qa_audit", "tender_qa_attachments", "tender_qa_clarifications",
			"tender_qa_sources", "tender_qa_answers", "tender_qa_packages", "tender_qa_questions"} {
			_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.`+tbl+` WHERE tender_number = $1`, number)
		}
	})
}

// newQAFixture — стенд QA; при заданном HUBTENDER_TEST_S3_ENDPOINT все файлы идут через MinIO
// (так весь существующий набор прогоняется и на S3-пути), иначе — bytea.
func newQAFixture(t *testing.T) *qaFixture {
	t.Helper()
	return newQAFixtureWithStore(t, storagetest.MinIOOrNil(t))
}

func newQAFixtureWithStore(t *testing.T, files *storage.Storage) *qaFixture {
	t.Helper()
	pool := qaITPool(t)
	f := &qaFixture{t: t, pool: pool, number: "qa-" + qaITRand()}
	f.otherNum = "qa-" + qaITRand()
	f.cleanupQA(f.number)
	f.cleanupQA(f.otherNum)
	f.v2 = f.newTender(f.number, 2, "2 days")
	f.v1 = f.newTender(f.number, 1, "0 days")
	f.other = f.newTender(f.otherNum, 1, "0 days")
	f.coord = f.newUser("administrator", "QA Координатор", `[]`)
	f.alice = f.newUser("engineer", "QA Алиса", `["/tenders", "/positions"]`)
	f.bob = f.newUser("engineer", "QA Боб", `["/tenders"]`)
	f.nobody = f.newUser("engineer", "QA Никто", `["/library"]`)

	qaRepo := repository.NewTenderQARepo(pool)
	qaRepo.SetFileStore(files)
	f.files = files
	h := NewTenderQAHandler(services.NewTenderQAService(qaRepo))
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
	f.router = r
	return f
}

type qaResp struct {
	*httptest.ResponseRecorder
}

func (f *qaFixture) do(user, method, path string, body any) qaResp {
	f.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return qaResp{rec}
}

func (f *qaFixture) doWithHeader(user, path, header, value string) qaResp {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Test-User", user)
	req.Header.Set(header, value)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return qaResp{rec}
}

func (f *qaFixture) upload(user, number, ownerType, ownerID, fileName string, data []byte, external bool) qaResp {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("owner_type", ownerType)
	_ = mw.WriteField("owner_id", ownerID)
	if external {
		_ = mw.WriteField("is_external", "true")
	}
	fw, _ := mw.CreateFormFile("file", fileName)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, f.base(number)+"/attachments", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Test-User", user)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return qaResp{rec}
}

// data декодирует {data: …} в v.
func (r qaResp) data(t *testing.T, v any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &env); err != nil {
		t.Fatalf("тело не JSON: %v\n%s", err, r.Body.String())
	}
	if err := json.Unmarshal(env.Data, v); err != nil {
		t.Fatalf("data не разобрана: %v\n%s", err, r.Body.String())
	}
}

// code возвращает code ошибки (плоский и вложенный error.code должны совпадать).
func (r qaResp) code(t *testing.T) string {
	t.Helper()
	var b struct {
		Code  string `json:"code"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &b); err != nil {
		t.Fatalf("тело ошибки не JSON: %v\n%s", err, r.Body.String())
	}
	if b.Code != b.Error.Code || b.Error.Message == "" || b.Detail != b.Error.Message {
		t.Fatalf("формат ошибки неполный: %s", r.Body.String())
	}
	return b.Code
}

func (r qaResp) want(t *testing.T, status int) {
	t.Helper()
	if r.Code != status {
		t.Fatalf("статус %d, ожидался %d: %s", r.Code, status, r.Body.String())
	}
}

// base — префикс маршрутов QA для номера тендера (с экранированием пути).
func (f *qaFixture) base(number string) string {
	return "/api/v1/tender-qa/" + url.PathEscape(number)
}

// createQuestion создаёт вопрос от имени user и возвращает его.
func (f *qaFixture) createQuestion(user, number, text string, extra map[string]any) repository.QAQuestionItem {
	f.t.Helper()
	body := map[string]any{"text": text}
	for k, v := range extra {
		body[k] = v
	}
	resp := f.do(user, http.MethodPost, f.base(number)+"/questions", body)
	resp.want(f.t, http.StatusCreated)
	var q repository.QAQuestionItem
	resp.data(f.t, &q)
	return q
}
