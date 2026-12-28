package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Постоянные (бессрочные) ссылки на файлы КП через HTTP на локальной тестовой БД
// (миграция 2026_12_tender_kp_share_permanent.sql). Без HUBTENDER_TEST_DATABASE_URL пропускается.

func kpEnsurePath(number string) string {
	return "/api/v1/tender-kp/" + url.PathEscape(number) + "/share-links"
}

func (f *kpFixture) ensureRec(user, number string) *httptest.ResponseRecorder {
	return f.send(f.router, user, http.MethodPost, kpEnsurePath(number), nil, "")
}

// ensureShares — постоянные ссылки всех файлов тендера фикстуры: file_id → url.
func (f *kpFixture) ensureShares(user string) map[string]string {
	f.t.Helper()
	rec := f.ensureRec(user, f.number)
	kpWant(f.t, rec, http.StatusOK)
	return f.decodeEnsured(rec)
}

func (f *kpFixture) decodeEnsured(rec *httptest.ResponseRecorder) map[string]string {
	f.t.Helper()
	var out struct {
		Links []map[string]string `json:"links"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Links == nil {
		f.t.Fatalf("ответ: %v %s", err, rec.Body.String())
	}
	m := map[string]string{}
	for _, l := range out.Links {
		if len(l) != 2 || l["file_id"] == "" || l["url"] == "" || m[l["file_id"]] != "" {
			f.t.Fatalf("элемент: %v", l)
		}
		m[l["file_id"]] = l["url"]
	}
	return m
}

func (f *kpFixture) linkRows(fileID string) int {
	f.t.Helper()
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_kp_share_links WHERE file_id = $1::uuid`, fileID)
	return n
}

func (f *kpFixture) linkAuthor(fileID string) string {
	f.t.Helper()
	return f.str(`SELECT created_by::text FROM public.tender_kp_share_links
		WHERE file_id = $1::uuid AND token IS NOT NULL AND revoked_at IS NULL`, fileID)
}

func TestTenderKPSharePermanent(t *testing.T) {
	f := newKPFixture(t)
	data := []byte("%PDF-1.4 постоянная ссылка")
	idA := f.uploadID(f.alice, "Монолит", "A.pdf", "application/pdf", data)
	idB := f.uploadID(f.alice, "Фасады", "B.pdf", "application/pdf", data)

	// Тендер без файлов: пустой массив, не null.
	rec := f.ensureRec(f.alice, f.otherNum)
	kpWant(t, rec, http.StatusOK)
	if strings.TrimSpace(rec.Body.String()) != `{"links":[]}` {
		t.Fatalf("пусто: %s", rec.Body.String())
	}

	// Права — как у создания ссылки.
	kpWant(t, f.ensureRec(f.nobody, f.number), http.StatusForbidden)
	kpWant(t, f.ensureRec("", f.number), http.StatusUnauthorized)
	kpWant(t, f.send(f.router, f.alice, http.MethodPost, kpEnsurePath(f.number), nil, "", "X-Test-Delegated", "1"), http.StatusForbidden)
	kpWant(t, f.ensureRec(f.alice, "no-such-"+f.number), http.StatusNotFound)

	// GET ничего не создаёт.
	f.list(f.alice)
	if items := f.shareList(f.alice, idA); len(items) != 0 {
		t.Fatalf("GET создал ссылки: %+v", items)
	}
	if f.linkRows(idA)+f.linkRows(idB) != 0 {
		t.Fatal("GET создал строки в БД")
	}

	// ttl_days 0 и отсутствие поля — одна и та же бессрочная ссылка; автор — автор файла.
	rec = f.createShare(f.bob, idA, `{"ttl_days":0}`)
	kpWant(t, rec, http.StatusCreated)
	if !strings.Contains(rec.Body.String(), `"expires_at":null`) {
		t.Fatalf("expires_at не null: %s", rec.Body.String())
	}
	first, token := f.mustShare(f.bob, idA, "0")
	rec = f.createShare(f.alice, idA, `{}`)
	kpWant(t, rec, http.StatusCreated)
	var noTTL kpShareCreatedJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &noTTL); err != nil {
		t.Fatal(err)
	}
	if noTTL.URL != first.URL || noTTL.ID != first.ID || noTTL.ExpiresAt != nil {
		t.Fatalf("без ttl_days: %+v, было %+v", noTTL, first)
	}
	if got := f.linkAuthor(idA); got != f.alice {
		t.Errorf("автор ссылки %s, ожидался автор файла %s", got, f.alice)
	}

	// Перенесённый файл (автора нет) и файл чужого тендера.
	gd, err := f.repo.Create(context.Background(), repository.KPFileInput{TenderNumber: f.number, Folder: "Из Диска", FileName: "d.pdf",
		Mime: "application/pdf", SizeBytes: 1, SHA256: strings.Repeat("a", 64), StorageKey: "gd/perm", Origin: "gdrive"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := f.repo.Create(context.Background(), repository.KPFileInput{TenderNumber: f.otherNum, FileName: "чужой.pdf",
		Mime: "application/pdf", SizeBytes: 1, SHA256: strings.Repeat("b", 64), StorageKey: "gd/foreign", Origin: "gdrive"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_kp_files WHERE id = $1::uuid`, foreign.ID)
	})
	kpWant(t, f.createShare(f.alice, foreign.ID, `{"ttl_days":0}`), http.StatusNotFound)
	kpWant(t, f.createShare(f.alice, "not-a-uuid", `{"ttl_days":0}`), http.StatusNotFound)

	// POST всех: все файлы тендера и только они; url совпадает с выданным по ttl 0; повтор — те же.
	links := f.ensureShares(f.bob)
	if len(links) != 3 || links[idA] != first.URL || links[idB] == "" || links[gd.ID] == "" || links[foreign.ID] != "" {
		t.Fatalf("ссылки: %v", links)
	}
	again := f.ensureShares(f.alice)
	for id, u := range links {
		if again[id] != u {
			t.Fatalf("повторный POST изменил url файла %s", id)
		}
		if f.linkRows(id) != 1 {
			t.Fatalf("строк на файл %s: %d", id, f.linkRows(id))
		}
	}
	if got := f.linkAuthor(idB); got != f.alice {
		t.Errorf("автор ссылки B %s, ожидался автор файла", got)
	}
	if got := f.linkAuthor(gd.ID); got != f.bob {
		t.Errorf("автор ссылки перенесённого %s, ожидался вызвавший %s", got, f.bob)
	}
	if f.linkRows(foreign.ID) != 0 {
		t.Error("для чужого тендера создана ссылка")
	}

	// Публичное открытие бессрочной — 200.
	rec = f.public(http.MethodGet, token)
	kpWant(t, rec, http.StatusOK)
	if rec.Body.String() != string(data) {
		t.Fatalf("тело %q", rec.Body.String())
	}
	kpWant(t, f.public(http.MethodHead, token), http.StatusOK)

	// Список: url только у живой постоянной, токена отдельным полем нет.
	term, _ := f.mustShare(f.alice, idA, "7")
	rec = f.send(f.router, f.alice, http.MethodGet, f.shareBase(idA), nil, "")
	kpWant(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), `"token"`) {
		t.Errorf("в списке есть поле token: %s", rec.Body.String())
	}
	items := f.shareList(f.alice, idA)
	if len(items) != 2 || items[0].ID != term.ID || items[0].URL != nil || items[0].ExpiresAt == nil {
		t.Fatalf("срочная в списке: %+v", items)
	}
	if items[1].ID != first.ID || items[1].URL == nil || *items[1].URL != first.URL || items[1].ExpiresAt != nil ||
		items[1].Status != "active" || items[1].OpenCount != 1 || !items[1].CanRevoke {
		t.Fatalf("постоянная в списке: %+v", items[1])
	}

	// Отзыв: не автор файла — 403; автор — 204; старый токен 410; следующий POST — новый токен.
	revokePath := f.shareBase(idA) + "/" + first.ID
	kpWant(t, f.send(f.router, f.bob, http.MethodDelete, revokePath, nil, ""), http.StatusForbidden)
	kpWant(t, f.send(f.router, f.alice, http.MethodDelete, revokePath, nil, ""), http.StatusNoContent)
	rec = f.public(http.MethodGet, token)
	kpWant(t, rec, http.StatusGone)
	if rec.Body.String() != "Ссылка отозвана" {
		t.Errorf("текст 410: %q", rec.Body.String())
	}
	if items = f.shareList(f.alice, idA); items[1].Status != "revoked" || items[1].URL != nil {
		t.Fatalf("отозванная в списке: %+v", items[1])
	}
	second, newToken := f.mustShare(f.alice, idA, "0")
	if newToken == token || second.ID == first.ID {
		t.Fatal("после отзыва вернулась прежняя ссылка")
	}
	if f.ensureShares(f.alice)[idA] != second.URL {
		t.Error("POST всех вернул не новую ссылку")
	}
	kpWant(t, f.public(http.MethodGet, newToken), http.StatusOK)
	kpWant(t, f.public(http.MethodGet, token), http.StatusGone)
}

// Старая ссылка, переведённая в бессрочные (срока нет, токен не хранится), открывается и видна
// в списке, но постоянной ссылкой файла не считается.
func TestTenderKPShareLegacyWithoutExpiry(t *testing.T) {
	f := newKPFixture(t)
	id := f.uploadID(f.alice, "Монолит", "A.pdf", "application/pdf", []byte("%PDF-1.4 старая ссылка"))
	old, token := f.mustShare(f.alice, id, "30")
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE public.tender_kp_share_links SET expires_at = NULL WHERE id = $1::uuid`, old.ID); err != nil {
		t.Fatal(err)
	}
	kpWant(t, f.public(http.MethodGet, token), http.StatusOK)

	perm := f.ensureShares(f.alice)[id]
	if perm == "" || perm == old.URL || f.linkRows(id) != 2 {
		t.Fatalf("постоянная ссылка %q, строк %d", perm, f.linkRows(id))
	}
	for _, l := range f.shareList(f.alice, id) {
		if l.ID == old.ID && (l.URL != nil || l.ExpiresAt != nil || l.Status != "active" || !l.CanRevoke) {
			t.Fatalf("старая в списке: %+v", l)
		}
	}

	// Отзыв старой не трогает постоянную.
	kpWant(t, f.send(f.router, f.alice, http.MethodDelete, f.shareBase(id)+"/"+old.ID, nil, ""), http.StatusNoContent)
	kpWant(t, f.public(http.MethodGet, token), http.StatusGone)
	if f.ensureShares(f.alice)[id] != perm {
		t.Fatal("после отзыва старой ссылки сменилась постоянная")
	}
}

// Параллельные вызовы дают одинаковый результат и одну строку на файл.
func TestTenderKPSharePermanentParallel(t *testing.T) {
	f := newKPFixture(t)
	var ids []string
	for _, name := range []string{"1.pdf", "2.pdf", "3.pdf", "4.pdf", "5.pdf"} {
		ids = append(ids, f.uploadID(f.alice, "ЭОМ", name, "application/pdf", []byte("%PDF")))
	}
	for round := 0; round < 5; round++ {
		if _, err := f.pool.Exec(context.Background(),
			`DELETE FROM public.tender_kp_share_links WHERE file_id = ANY($1::text[]::uuid[])`, ids); err != nil {
			t.Fatal(err)
		}
		const n = 8
		recs := make([]*httptest.ResponseRecorder, n)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				recs[i] = f.ensureRec(f.alice, f.number)
			}()
		}
		close(start)
		wg.Wait()
		var want map[string]string
		for i, rec := range recs {
			kpWant(t, rec, http.StatusOK)
			got := f.decodeEnsured(rec)
			if len(got) != len(ids) {
				t.Fatalf("раунд %d, вызов %d: ссылок %d", round, i, len(got))
			}
			if want == nil {
				want = got
				continue
			}
			for id, u := range want {
				if got[id] != u {
					t.Fatalf("раунд %d: разные url у файла %s", round, id)
				}
			}
		}
		for _, id := range ids {
			if f.linkRows(id) != 1 {
				t.Fatalf("раунд %d: строк на файл %d", round, f.linkRows(id))
			}
		}
	}
}
