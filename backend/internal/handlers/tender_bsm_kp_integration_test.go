package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/middleware"
	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
)

// Привязка строк БСМ к файлам КП и внешние ссылки при выгрузке (миграции 2026_12_tender_bsm.sql,
// 2026_12_tender_kp_files.sql, 2026_12_tender_kp_share_links.sql, 2026_12_tender_bsm_kp_file.sql,
// 2026_12_tender_kp_share_permanent.sql).
// Без HUBTENDER_TEST_DATABASE_URL пропускается.

type bsmKPFixture struct {
	*kpFixture
	bsm http.Handler
}

func newBsmKPFixture(t *testing.T) *bsmKPFixture {
	t.Helper()
	f := newKPFixture(t)
	qaRepo := repository.NewTenderQARepo(f.pool)
	qaRepo.SetFileStore(f.files)
	kpRepo := repository.NewTenderKPRepo(f.pool)
	kpRepo.SetFileStore(f.files)
	kpSvc := services.NewTenderKPService(services.NewTenderQAService(qaRepo), kpRepo).WithBaseURL(kpTestBaseURL)
	bsmH := NewTenderBsmHandler(services.NewTenderBsmService(repository.NewTenderBsmRepo(f.pool)).WithKP(kpSvc))
	kpH := NewTenderKPHandler(kpSvc)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if uid := req.Header.Get("X-Test-User"); uid != "" {
				req = req.WithContext(context.WithValue(req.Context(), middleware.CtxUser, &middleware.AuthUser{ID: uid}))
			}
			next.ServeHTTP(w, req)
		})
	})
	r.Get("/api/v1/tenders/{id}/bsm", bsmH.List)
	r.Post("/api/v1/tenders/{id}/bsm/items", bsmH.CreateItem)
	r.Patch("/api/v1/tenders/{id}/bsm/items/{itemId}", bsmH.UpdateItem)
	r.Post("/api/v1/tenders/{id}/bsm/items/delete", bsmH.DeleteItems)
	r.Post("/api/v1/tenders/{id}/bsm/kp-links", bsmH.KPLinks)
	kpH.RegisterPublic(r)
	return &bsmKPFixture{kpFixture: f, bsm: r}
}

func (f *bsmKPFixture) call(user, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	ct := ""
	if body != "" {
		ct = "application/json"
	}
	return f.send(f.bsm, user, method, path, strings.NewReader(body), ct)
}

func (f *bsmKPFixture) bsmBase(tenderID string) string { return "/api/v1/tenders/" + tenderID + "/bsm" }

// newItem создаёт ручную строку БСМ и возвращает её id.
func (f *bsmKPFixture) newItem(user, tenderID, name string) string {
	f.t.Helper()
	rec := f.call(user, http.MethodPost, f.bsmBase(tenderID)+"/items",
		`{"name":"`+name+`","unit_code":"шт","price_per_unit":10}`)
	kpWant(f.t, rec, http.StatusCreated)
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}
	return out.Data.ID
}

type bsmKPItemJSON struct {
	ID         string  `json:"id"`
	KPFileID   *string `json:"kp_file_id"`
	KPFileName *string `json:"kp_file_name"`
}

func (f *bsmKPFixture) listItems(user, tenderID string) map[string]bsmKPItemJSON {
	f.t.Helper()
	rec := f.call(user, http.MethodGet, f.bsmBase(tenderID), "")
	kpWant(f.t, rec, http.StatusOK)
	var out struct {
		Data struct {
			Items []bsmKPItemJSON `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}
	m := map[string]bsmKPItemJSON{}
	for _, it := range out.Data.Items {
		m[it.ID] = it
	}
	return m
}

func (f *bsmKPFixture) patchKP(user, tenderID, itemID, value string) *httptest.ResponseRecorder {
	return f.call(user, http.MethodPatch, f.bsmBase(tenderID)+"/items/"+itemID, `{"kp_file_id":`+value+`}`)
}

type bsmKPLinksJSON struct {
	Links []struct {
		KPFileID  string    `json:"kp_file_id"`
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	} `json:"links"`
	QuoteLinks []struct {
		QuoteLink string `json:"quote_link"`
		KPFileID  string `json:"kp_file_id"`
	} `json:"quote_links"`
}

// checkBsmTTL — срок ссылки выгрузки БСМ ≈90 дней.
func checkBsmTTL(t *testing.T, expiresAt time.Time) {
	t.Helper()
	if d := time.Until(expiresAt); d < 89*24*time.Hour || d > 90*24*time.Hour+time.Hour {
		t.Errorf("срок %v, ожидалось ≈90 дней", d)
	}
}

func TestTenderBsmKPFile_PatchListAndForeignFile(t *testing.T) {
	f := newBsmKPFixture(t)
	fileA := f.uploadID(f.alice, "", "КП-A.pdf", "application/pdf", []byte("%PDF-A"))

	// Файл другого тендера (номер без версии другой).
	var foreign string
	f.scan(&foreign, `INSERT INTO public.tender_kp_files (tender_number, file_name, size_bytes, sha256, storage_key)
	                  VALUES ($1, 'foreign.pdf', 1, 'x', 'foreign-key') RETURNING id::text`, f.otherNum)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_kp_files WHERE tender_number = $1`, f.otherNum)
	})

	item := f.newItem(f.alice, f.v2, "Арматура")

	// Новая строка без привязки: поля есть и равны null.
	if it := f.listItems(f.alice, f.v2)[item]; it.KPFileID != nil || it.KPFileName != nil {
		t.Fatalf("новая строка: %+v", it)
	}

	// Чужой файл → 400 с текстом из ТЗ; несуществующий → тоже 400; мусор → 400.
	rec := f.patchKP(f.alice, f.v2, item, `"`+foreign+`"`)
	kpWant(t, rec, http.StatusBadRequest)
	if !strings.Contains(rec.Body.String(), "Файл КП не относится к этому тендеру") {
		t.Errorf("текст ошибки: %s", rec.Body.String())
	}
	kpWant(t, f.patchKP(f.alice, f.v2, item, `"00000000-0000-0000-0000-000000000001"`), http.StatusBadRequest)
	kpWant(t, f.patchKP(f.alice, f.v2, item, `"zzz"`), http.StatusBadRequest)
	kpWant(t, f.patchKP(f.alice, f.v2, item, `5`), http.StatusBadRequest)
	if it := f.listItems(f.alice, f.v2)[item]; it.KPFileID != nil {
		t.Fatalf("после отказов привязка появилась: %+v", it)
	}

	// Свой файл: любая версия расчёта с тем же номером подходит (v1 и v2). Ответ PATCH — строка с файлом.
	rec = f.patchKP(f.alice, f.v2, item, `"`+fileA+`"`)
	kpWant(t, rec, http.StatusOK)
	var patched struct {
		Data bsmKPItemJSON `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Data.KPFileID == nil || *patched.Data.KPFileID != fileA ||
		patched.Data.KPFileName == nil || *patched.Data.KPFileName != "КП-A.pdf" {
		t.Fatalf("ответ PATCH: %+v", patched.Data)
	}
	if it := f.listItems(f.alice, f.v2)[item]; it.KPFileID == nil || *it.KPFileID != fileA || *it.KPFileName != "КП-A.pdf" {
		t.Fatalf("GET: %+v", it)
	}
	item1 := f.newItem(f.alice, f.v1, "Бетон")
	kpWant(t, f.patchKP(f.alice, f.v1, item1, `"`+fileA+`"`), http.StatusOK)

	// Другое поле без kp_file_id привязку не трогает.
	kpWant(t, f.call(f.alice, http.MethodPatch, f.bsmBase(f.v2)+"/items/"+item, `{"name":"Арматура А500"}`), http.StatusOK)
	if it := f.listItems(f.alice, f.v2)[item]; it.KPFileID == nil {
		t.Fatalf("PATCH без kp_file_id снял привязку")
	}

	// null снимает привязку.
	kpWant(t, f.patchKP(f.alice, f.v2, item, `null`), http.StatusOK)
	if it := f.listItems(f.alice, f.v2)[item]; it.KPFileID != nil || it.KPFileName != nil {
		t.Fatalf("после null: %+v", it)
	}

	// Удаление файла КП обнуляет привязку, строка остаётся.
	kpWant(t, f.patchKP(f.alice, f.v2, item, `"`+fileA+`"`), http.StatusOK)
	rec = f.send(f.router, f.alice, http.MethodDelete, f.base()+"/"+fileA, nil, "")
	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Fatalf("удаление файла КП: %d %s", rec.Code, rec.Body.String())
	}
	it, ok := f.listItems(f.alice, f.v2)[item]
	if !ok || it.KPFileID != nil || it.KPFileName != nil {
		t.Fatalf("после удаления файла: %+v (есть=%v)", it, ok)
	}
}

func TestTenderBsmKPFile_KPLinks(t *testing.T) {
	f := newBsmKPFixture(t)
	dataA, dataB := []byte("%PDF-1.4 файл А"), []byte("%PDF-1.4 файл Б")
	fileA := f.uploadID(f.alice, "", "КП-A.pdf", "application/pdf", dataA)
	fileB := f.uploadID(f.alice, "", "КП-B.pdf", "application/pdf", dataB)
	fileC := f.uploadID(f.alice, "", "КП-C.pdf", "application/pdf", []byte("%PDF-C"))

	linksURL := f.bsmBase(f.v2) + "/kp-links"

	// Нет привязанных файлов → пустой массив (не null).
	rec := f.call(f.alice, http.MethodPost, linksURL, "")
	kpWant(t, rec, http.StatusOK)
	if strings.TrimSpace(rec.Body.String()) != `{"links":[],"quote_links":[]}` {
		t.Fatalf("пусто: %s", rec.Body.String())
	}

	// Две строки на файл A, одна на B, одна удалённая на C, одна без файла.
	i1, i2, i3, i4 := f.newItem(f.alice, f.v2, "М1"), f.newItem(f.alice, f.v2, "М2"),
		f.newItem(f.alice, f.v2, "М3"), f.newItem(f.alice, f.v2, "М4")
	f.newItem(f.alice, f.v2, "Без файла")
	for item, file := range map[string]string{i1: fileA, i2: fileA, i3: fileB, i4: fileC} {
		kpWant(t, f.patchKP(f.alice, f.v2, item, `"`+file+`"`), http.StatusOK)
	}
	kpWant(t, f.call(f.alice, http.MethodPost, f.bsmBase(f.v2)+"/items/delete", `{"ids":["`+i4+`"]}`), http.StatusOK)

	// Права: без доступа к КП → 403; без входа → 401; чужого/несуществующего тендера нет → 404.
	kpWant(t, f.call(f.nobody, http.MethodPost, linksURL, ""), http.StatusForbidden)
	kpWant(t, f.call("", http.MethodPost, linksURL, ""), http.StatusUnauthorized)
	kpWant(t, f.call(f.alice, http.MethodPost, f.bsmBase("00000000-0000-0000-0000-000000000001")+"/kp-links", ""), http.StatusNotFound)

	rec = f.call(f.alice, http.MethodPost, linksURL, "")
	kpWant(t, rec, http.StatusOK)
	var out bsmKPLinksJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Links) != 2 {
		t.Fatalf("ссылок %d, ожидалось 2 (A и B): %s", len(out.Links), rec.Body.String())
	}
	want := map[string][]byte{fileA: dataA, fileB: dataB}
	seen := map[string]bool{}
	for _, l := range out.Links {
		data, ok := want[l.KPFileID]
		if !ok || seen[l.KPFileID] {
			t.Fatalf("лишняя или повторная ссылка: %+v", l)
		}
		seen[l.KPFileID] = true
		if !strings.HasPrefix(l.URL, "https://portal.test/k/") {
			t.Fatalf("url %q", l.URL)
		}
		checkBsmTTL(t, l.ExpiresAt)
		pub := f.send(f.bsm, "", http.MethodGet, strings.TrimPrefix(l.URL, "https://portal.test"), nil, "")
		kpWant(t, pub, http.StatusOK)
		if pub.Body.String() != string(data) {
			t.Fatalf("тело по ссылке на %s: %q", l.KPFileID, pub.Body.String())
		}
	}

	// Повторный вызов — новые ссылки (токены отличаются), автор — вызвавший.
	rec = f.call(f.alice, http.MethodPost, linksURL, "")
	kpWant(t, rec, http.StatusOK)
	var again bsmKPLinksJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if len(again.Links) != 2 {
		t.Fatalf("повтор: %d", len(again.Links))
	}
	for _, a := range again.Links {
		for _, o := range out.Links {
			if a.URL == o.URL {
				t.Fatalf("ссылка переиспользована: %s", a.URL)
			}
		}
	}
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_kp_share_links WHERE file_id = $1::uuid AND created_by = $2::uuid`, fileA, f.alice)
	if n != 2 {
		t.Fatalf("ссылок на файл A от alice: %d, ожидалось 2", n)
	}

	// Постоянные ссылки выгрузку БСМ не меняют: по-прежнему новые ссылки на 90 дней.
	permanent := f.ensureShares(f.alice)
	rec = f.call(f.alice, http.MethodPost, linksURL, "")
	kpWant(t, rec, http.StatusOK)
	var third bsmKPLinksJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &third); err != nil {
		t.Fatal(err)
	}
	if len(third.Links) != 2 {
		t.Fatalf("после постоянных ссылок: %d", len(third.Links))
	}
	for _, l := range third.Links {
		if l.URL == permanent[l.KPFileID] {
			t.Errorf("БСМ выдал постоянную ссылку: %s", l.URL)
		}
		checkBsmTTL(t, l.ExpiresAt)
	}
}

// Ссылка на КП, записанная в quote_link строки без привязки к файлу.
func TestTenderBsmKPFile_KPLinksFromQuoteLink(t *testing.T) {
	f := newBsmKPFixture(t)
	upload := func(name string) string {
		return f.uploadID(f.alice, "", name, "application/pdf", []byte("%PDF "+name))
	}
	fileA, fileB, fileC, fileD := upload("A.pdf"), upload("B.pdf"), upload("C.pdf"), upload("D.pdf")
	fileE, fileF := upload("E.pdf"), upload("F.pdf")

	var foreign string
	f.scan(&foreign, `INSERT INTO public.tender_kp_files (tender_number, file_name, size_bytes, sha256, storage_key)
	                  VALUES ($1, 'foreign.pdf', 1, 'x', 'foreign-quote') RETURNING id::text`, f.otherNum)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_kp_files WHERE id = $1::uuid`, foreign)
	})
	rec := f.ensureRec(f.alice, f.otherNum)
	kpWant(t, rec, http.StatusOK)
	foreignURL := f.decodeEnsured(rec)[foreign]
	permanent := f.ensureShares(f.alice)

	// C — истёкшая ссылка со сроком, D — отозванная постоянная.
	expired, _ := f.mustShare(f.alice, fileC, "1")
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE public.tender_kp_share_links SET expires_at = now() - interval '1 day' WHERE id = $1::uuid`, expired.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE public.tender_kp_share_links SET revoked_at = now() WHERE file_id = $1::uuid`, fileD); err != nil {
		t.Fatal(err)
	}

	row := func(quote string) string {
		id := f.newItem(f.alice, f.v2, "Материал")
		if _, err := f.pool.Exec(context.Background(),
			`UPDATE public.tender_bsm_items SET quote_link = $2 WHERE id = $1::uuid`, id, quote); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// A — и по привязке, и по ссылке: одна ссылка на файл.
	kpWant(t, f.patchKP(f.alice, f.v2, f.newItem(f.alice, f.v2, "Привязка"), `"`+fileA+`"`), http.StatusOK)
	row(permanent[fileA])
	quoteB := strings.Replace(permanent[fileB], "https://portal.test/k/", "https://kp.su10.ru/", 1) + "?from=excel"
	row("  " + quoteB + " \t\n")
	row(quoteB) // та же ссылка во второй строке — один элемент quote_links
	row(expired.URL)
	row(permanent[fileD])
	// Не распознаются: чужой тендер, Google, похожий на токен путь, удалённая строка,
	// quote_link строки с привязкой.
	row(foreignURL)
	row("https://drive.google.com/file/d/1AbCdEfGhIjKlMnOpQrStUvWxYz012345/view")
	row("https://example.com/AAAAAAAAAAAA")
	deleted := row(permanent[fileE])
	kpWant(t, f.call(f.alice, http.MethodPost, f.bsmBase(f.v2)+"/items/delete", `{"ids":["`+deleted+`"]}`), http.StatusOK)
	bound := row(permanent[fileF])
	kpWant(t, f.patchKP(f.alice, f.v2, bound, `"`+fileA+`"`), http.StatusOK)

	rec = f.call(f.alice, http.MethodPost, f.bsmBase(f.v2)+"/kp-links", "")
	kpWant(t, rec, http.StatusOK)
	var out bsmKPLinksJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	gotFiles := map[string]int{}
	for _, l := range out.Links {
		gotFiles[l.KPFileID]++
		checkBsmTTL(t, l.ExpiresAt)
		if l.URL == permanent[l.KPFileID] {
			t.Errorf("выдана постоянная ссылка: %s", l.URL)
		}
		kpWant(t, f.send(f.bsm, "", http.MethodGet, strings.TrimPrefix(l.URL, "https://portal.test"), nil, ""), http.StatusOK)
	}
	if len(out.Links) != 4 || gotFiles[fileA] != 1 || gotFiles[fileB] != 1 || gotFiles[fileC] != 1 || gotFiles[fileD] != 1 {
		t.Fatalf("links: %s", rec.Body.String())
	}
	quotes := map[string]string{}
	for _, q := range out.QuoteLinks {
		quotes[q.QuoteLink] = q.KPFileID
	}
	want := map[string]string{permanent[fileA]: fileA, quoteB: fileB, expired.URL: fileC, permanent[fileD]: fileD}
	if len(out.QuoteLinks) != len(want) {
		t.Fatalf("quote_links: %s", rec.Body.String())
	}
	for quote, file := range want {
		if quotes[quote] != file {
			t.Errorf("quote_links[%q]=%q, ожидался %q", quote, quotes[quote], file)
		}
	}
}
