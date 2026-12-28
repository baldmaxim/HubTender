package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/su10/hubtender/backend/internal/tenderkp"
)

// Внешние ссылки на файлы КП через HTTP на локальной тестовой БД
// (миграции 2026_12_tender_kp_files.sql, 2026_12_tender_kp_share_links.sql, 2026_12_tender_kp_share_permanent.sql).
// Без HUBTENDER_TEST_DATABASE_URL пропускается.

const kpSharePrefix = "https://portal.test/k/"

type kpShareCreatedJSON struct {
	ID        string     `json:"id"`
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type kpShareItemJSON struct {
	ID            string     `json:"id"`
	URL           *string    `json:"url"`
	ExpiresAt     *time.Time `json:"expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName *string    `json:"created_by_name"`
	RevokedAt     *time.Time `json:"revoked_at"`
	OpenCount     int        `json:"open_count"`
	LastOpenedAt  *time.Time `json:"last_opened_at"`
	CanRevoke     bool       `json:"can_revoke"`
	Status        string     `json:"status"`
}

func (f *kpFixture) shareBase(fileID string) string { return f.base() + "/" + fileID + "/share-links" }

func (f *kpFixture) createShare(user, fileID, body string) *httptest.ResponseRecorder {
	return f.send(f.router, user, http.MethodPost, f.shareBase(fileID), strings.NewReader(body), "application/json")
}

func (f *kpFixture) mustShare(user, fileID string, ttl string) (kpShareCreatedJSON, string) {
	f.t.Helper()
	rec := f.createShare(user, fileID, `{"ttl_days":`+ttl+`}`)
	kpWant(f.t, rec, http.StatusCreated)
	var c kpShareCreatedJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		f.t.Fatal(err)
	}
	if !strings.HasPrefix(c.URL, kpSharePrefix) {
		f.t.Fatalf("url %q", c.URL)
	}
	token := strings.TrimPrefix(c.URL, kpSharePrefix)
	if !tenderkp.ValidShareToken(token) {
		f.t.Fatalf("токен %q", token)
	}
	return c, token
}

func (f *kpFixture) public(method, token string, hdr ...string) *httptest.ResponseRecorder {
	return f.send(f.router, "", method, "/k/"+token, nil, "", hdr...)
}

// publicLong — запасной длинный путь того же обработчика.
func (f *kpFixture) publicLong(method, token string, hdr ...string) *httptest.ResponseRecorder {
	return f.send(f.router, "", method, "/api/v1/public/kp-share/"+token, nil, "", hdr...)
}

func (f *kpFixture) shareList(user, fileID string) []kpShareItemJSON {
	f.t.Helper()
	rec := f.send(f.router, user, http.MethodGet, f.shareBase(fileID), nil, "")
	kpWant(f.t, rec, http.StatusOK)
	var out struct {
		Items []kpShareItemJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatalf("список: %v %s", err, rec.Body.String())
	}
	return out.Items
}

func (f *kpFixture) uploadID(user, folder, name, mime string, data []byte) string {
	f.t.Helper()
	rec := f.upload(user, folder, name, mime, data)
	kpWant(f.t, rec, http.StatusCreated)
	var created kpFileJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		f.t.Fatal(err)
	}
	return created.ID
}

func TestTenderKPShareLinks(t *testing.T) {
	f := newKPFixture(t)
	data := []byte("%PDF-1.4 внешняя ссылка")
	id := f.uploadID(f.alice, "Механика", "КП.pdf", "application/pdf", data)

	// Некорректные запросы: срок, тело, права, чужой тендер.
	for _, body := range []string{`{"ttl_days":3}`, `{"ttl_days":-1}`, ``, `{"ttl_days":7.5}`, `{"ttl_days":"7"}`, `{"ttl_days":7,"x":1}`} {
		rec := f.createShare(f.alice, id, body)
		kpWant(t, rec, http.StatusBadRequest)
		if c := kpCode(t, rec); c != "kp_bad_request" {
			t.Errorf("тело %q: код %q", body, c)
		}
	}
	kpWant(t, f.createShare(f.nobody, id, `{"ttl_days":7}`), http.StatusForbidden)
	kpWant(t, f.createShare("", id, `{"ttl_days":7}`), http.StatusUnauthorized)
	rec := f.send(f.router, f.alice, http.MethodPost, f.shareBase(id), strings.NewReader(`{"ttl_days":7}`), "application/json", "X-Test-Delegated", "1")
	kpWant(t, rec, http.StatusForbidden)
	otherPath := "/api/v1/tender-kp/" + f.otherNum + "/files/" + id + "/share-links"
	kpWant(t, f.send(f.router, f.alice, http.MethodPost, otherPath, strings.NewReader(`{"ttl_days":7}`), "application/json"), http.StatusNotFound)
	kpWant(t, f.send(f.router, f.alice, http.MethodGet, otherPath, nil, ""), http.StatusNotFound)
	kpWant(t, f.createShare(f.alice, "00000000-0000-0000-0000-000000000001", `{"ttl_days":7}`), http.StatusNotFound)
	kpWant(t, f.createShare(f.alice, "not-a-uuid", `{"ttl_days":7}`), http.StatusNotFound)

	// Создание: 201, url с токеном, срок ≈ 7 дней по часам БД.
	link, token := f.mustShare(f.alice, id, "7")
	if link.ExpiresAt == nil {
		t.Fatal("у ссылки со сроком нет expires_at")
	}
	if d := time.Until(*link.ExpiresAt); d < 6*24*time.Hour+23*time.Hour || d > 7*24*time.Hour+time.Hour {
		t.Errorf("срок %v", d)
	}
	var stored int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM public.tender_kp_share_links WHERE token_hash = $1 AND token_hash <> $2`,
		tenderkp.HashShareToken(token), token).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("хэш токена в БД: %d, %v", stored, err)
	}

	// Публичный GET без входа: файл inline, закрытые заголовки, без внутренностей.
	rec = f.public(http.MethodGet, token, "X-Real-IP", "203.0.113.7", "User-Agent", "kp-test/1.0")
	kpWant(t, rec, http.StatusOK)
	if rec.Body.String() != string(data) {
		t.Fatalf("тело %q", rec.Body.String())
	}
	h := rec.Header()
	for k, want := range map[string]string{
		"Content-Type": "application/pdf", "Cache-Control": "private, no-store", "Referrer-Policy": "no-referrer",
		"X-Robots-Tag": "noindex, nofollow", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
	} {
		if got := h.Get(k); got != want {
			t.Errorf("заголовок %s=%q, ожидался %q", k, got, want)
		}
	}
	if cd := h.Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") || !strings.Contains(cd, "filename*=UTF-8''") {
		t.Errorf("Content-Disposition %q", cd)
	}
	if h.Get("ETag") != "" {
		t.Errorf("ETag в публичном ответе: %q", h.Get("ETag"))
	}
	if strings.Contains(rec.Body.String()+h.Get("Content-Disposition"), f.number) {
		t.Error("в ответе виден номер тендера")
	}

	// Запасной длинный путь отвечает так же (тело и заголовки), в том числе HEAD.
	long := f.publicLong(http.MethodGet, token)
	kpWant(t, long, http.StatusOK)
	if long.Body.String() != string(data) || long.Header().Get("Content-Disposition") != h.Get("Content-Disposition") ||
		long.Header().Get("Content-Type") != h.Get("Content-Type") {
		t.Error("длинный путь отвечает иначе, чем /k/")
	}
	kpWant(t, f.publicLong(http.MethodHead, token), http.StatusOK)

	// HEAD: заголовки без тела, в журнал не пишется.
	rec = f.public(http.MethodHead, token)
	kpWant(t, rec, http.StatusOK)
	if rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != strconv.Itoa(len(data)) {
		t.Errorf("HEAD: тело %d, Content-Length %q", rec.Body.Len(), rec.Header().Get("Content-Length"))
	}

	// Журнал: одно открытие (GET), ip и UA записаны, счётчик в списке.
	var opens int
	var ip, ua string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*), coalesce(max(ip), ''), coalesce(max(user_agent), '')
		 FROM public.tender_kp_share_opens WHERE link_id = $1::uuid`, link.ID).Scan(&opens, &ip, &ua); err != nil {
		t.Fatal(err)
	}
	if opens != 2 || ip != "203.0.113.7" || ua != "kp-test/1.0" {
		t.Fatalf("журнал: %d открытий, ip %q, ua %q", opens, ip, ua)
	}
	items := f.shareList(f.bob, id)
	if len(items) != 1 || items[0].ID != link.ID || items[0].Status != "active" || items[0].OpenCount != 2 ||
		items[0].LastOpenedAt == nil || items[0].CanRevoke || items[0].RevokedAt != nil ||
		items[0].CreatedByName == nil || *items[0].CreatedByName != "QA Алиса" {
		t.Fatalf("список (bob): %+v", items)
	}
	if got := f.shareList(f.alice, id); !got[0].CanRevoke {
		t.Error("автор не может отозвать")
	}
	if got := f.shareList(f.coord, id); !got[0].CanRevoke {
		t.Error("координатор не может отозвать")
	}

	// Токен неверного формата и неизвестный — 404 без деталей.
	for _, tok := range []string{"short", "AAAAAAAAAAAA", strings.Repeat("A", 43), "AAAAAAAAAA-_", "!!!!!!!!!!!!"} {
		rec = f.public(http.MethodGet, tok)
		kpWant(t, rec, http.StatusNotFound)
		kpWant(t, f.publicLong(http.MethodGet, tok), http.StatusNotFound)
		if strings.Contains(rec.Header().Get("Content-Type"), "json") {
			t.Errorf("404 не text/plain: %q", rec.Header().Get("Content-Type"))
		}
	}

	// Отзыв: чужой — 403, чужой тендер/файл — 404, автор — 204, повтор — 204; дальше 410.
	revoke := func(user, path string) *httptest.ResponseRecorder {
		return f.send(f.router, user, http.MethodDelete, path, nil, "")
	}
	kpWant(t, revoke(f.bob, f.shareBase(id)+"/"+link.ID), http.StatusForbidden)
	kpWant(t, revoke(f.alice, otherPath+"/"+link.ID), http.StatusNotFound)
	kpWant(t, revoke(f.alice, f.shareBase(id)+"/00000000-0000-0000-0000-000000000001"), http.StatusNotFound)
	kpWant(t, revoke(f.alice, f.shareBase(id)+"/zzz"), http.StatusNotFound)
	kpWant(t, f.public(http.MethodGet, token), http.StatusOK)
	kpWant(t, revoke(f.alice, f.shareBase(id)+"/"+link.ID), http.StatusNoContent)
	var revokedAt time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT revoked_at FROM public.tender_kp_share_links WHERE id = $1::uuid`, link.ID).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	kpWant(t, revoke(f.coord, f.shareBase(id)+"/"+link.ID), http.StatusNoContent)
	var revokedAt2 time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT revoked_at FROM public.tender_kp_share_links WHERE id = $1::uuid`, link.ID).Scan(&revokedAt2); err != nil || !revokedAt.Equal(revokedAt2) {
		t.Fatalf("повторный отзыв сдвинул revoked_at: %v → %v (%v)", revokedAt, revokedAt2, err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec = f.public(method, token)
		kpWant(t, rec, http.StatusGone)
		if method == http.MethodGet && rec.Body.String() != "Ссылка отозвана" {
			t.Errorf("текст 410: %q", rec.Body.String())
		}
	}
	if items = f.shareList(f.alice, id); items[0].Status != "revoked" || items[0].RevokedAt == nil || items[0].OpenCount != 3 {
		t.Fatalf("список после отзыва: %+v", items[0])
	}

	// Истёкшая — 410 с другим текстом; отозванная приоритетнее истёкшей; координатор отзывает чужую.
	exp, expToken := f.mustShare(f.bob, id, "1")
	expire := func(linkID string) {
		t.Helper()
		if _, err := f.pool.Exec(context.Background(),
			`UPDATE public.tender_kp_share_links SET expires_at = now() - interval '1 minute' WHERE id = $1::uuid`, linkID); err != nil {
			t.Fatal(err)
		}
	}
	expire(exp.ID)
	rec = f.public(http.MethodGet, expToken)
	kpWant(t, rec, http.StatusGone)
	if rec.Body.String() != "Срок действия ссылки истёк" {
		t.Errorf("текст 410: %q", rec.Body.String())
	}
	items = f.shareList(f.alice, id)
	if len(items) != 2 || items[0].ID != exp.ID || items[0].Status != "expired" || items[1].Status != "revoked" {
		t.Fatalf("порядок и статусы: %+v", items)
	}
	kpWant(t, revoke(f.coord, f.shareBase(id)+"/"+exp.ID), http.StatusNoContent)
	rec = f.public(http.MethodGet, expToken)
	if rec.Code != http.StatusGone || rec.Body.String() != "Ссылка отозвана" {
		t.Errorf("отозванная и истёкшая: %d %q", rec.Code, rec.Body.String())
	}
	if items = f.shareList(f.alice, id); items[0].Status != "revoked" {
		t.Errorf("статус отозванной и истёкшей: %q", items[0].Status)
	}

	// Не pdf/картинка — attachment + octet-stream.
	xid := f.uploadID(f.alice, "", "расчёт.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []byte("xlsx"))
	_, xtoken := f.mustShare(f.alice, xid, "30")
	rec = f.public(http.MethodGet, xtoken)
	kpWant(t, rec, http.StatusOK)
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("xlsx: %q, %q", cd, rec.Header().Get("Content-Type"))
	}

	// Удаление файла удаляет его ссылки: токен больше не находится.
	kpWant(t, f.send(f.router, f.alice, http.MethodDelete, f.base()+"/"+xid, nil, ""), http.StatusNoContent)
	kpWant(t, f.public(http.MethodGet, xtoken), http.StatusNotFound)
}
