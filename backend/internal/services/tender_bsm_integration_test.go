package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/su10/hubtender/backend/internal/repository"
)

// БСМ на реальной БД (обновление из расчёта по затрате с порогом, импорт, правки). Только изолированная
// тестовая БД (имя содержит "test"); без переменной окружения тест пропускается:
//
//	HUBTENDER_TEST_DATABASE_URL='postgres://…/hubtender_test?sslmode=disable' \
//	  go test ./internal/services/ -run TenderBsm -v

func bsmTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("HUBTENDER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HUBTENDER_TEST_DATABASE_URL не задан — интеграционный тест пропущен")
	}
	name := dsn
	if i := strings.IndexByte(name, '?'); i >= 0 {
		name = name[:i]
	}
	name = name[strings.LastIndexByte(name, '/')+1:]
	if !strings.Contains(strings.ToLower(name), "test") {
		t.Fatalf("имя БД %q не содержит \"test\": деструктивные фикстуры отклонены", name)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type bsmFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	tenderID string
	posID    string
	catID    string // категория затрат; в ней dccID и dcc2ID
	dccID    string
	dcc2ID   string
	cat3ID   string // другая категория с одной детализацией dcc3ID
	dcc3ID   string
	mat      map[string]string // m1, m2, m3 → material_names.id
}

func (f *bsmFixture) scan(q string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.pool.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		f.t.Fatalf("fixture: %v\n%s", err, q)
	}
	return s
}

func (f *bsmFixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), q, args...); err != nil {
		f.t.Fatalf("fixture: %v\n%s", err, q)
	}
}

func newBsmFixture(t *testing.T) *bsmFixture {
	t.Helper()
	pool := bsmTestPool(t)
	tag := fmt.Sprintf("%d", os.Getpid())
	f := &bsmFixture{t: t, pool: pool, mat: map[string]string{}}

	f.exec(`INSERT INTO public.units (code, name) VALUES ('м2','м2'), ('шт','шт') ON CONFLICT (code) DO NOTHING`)
	f.catID = f.scan(`INSERT INTO public.cost_categories (name, unit) VALUES ($1,'м2') RETURNING id::text`, "itest-bsm-cat-"+tag)
	f.dccID = f.scan(`INSERT INTO public.detail_cost_categories (cost_category_id, location, name, unit, order_num)
	                  VALUES ($1::uuid,'itest-loc',$2,'м2',5) RETURNING id::text`, f.catID, "itest-bsm-dcc-"+tag)
	f.dcc2ID = f.scan(`INSERT INTO public.detail_cost_categories (cost_category_id, location, name, unit, order_num)
	                   VALUES ($1::uuid,'itest-loc2',$2,'м2',6) RETURNING id::text`, f.catID, "itest-bsm-dcc2-"+tag)
	f.cat3ID = f.scan(`INSERT INTO public.cost_categories (name, unit) VALUES ($1,'м2') RETURNING id::text`, "itest-bsm-cat3-"+tag)
	f.dcc3ID = f.scan(`INSERT INTO public.detail_cost_categories (cost_category_id, location, name, unit, order_num)
	                   VALUES ($1::uuid,'itest-loc3',$2,'м2',7) RETURNING id::text`, f.cat3ID, "itest-bsm-dcc3-"+tag)
	for _, k := range []string{"m1", "m2", "m3"} {
		f.mat[k] = f.scan(`INSERT INTO public.material_names (name, unit) VALUES ($1,'шт') RETURNING id::text`,
			"itest-bsm-"+k+"-"+tag)
	}
	f.tenderID = f.scan(`INSERT INTO public.tenders (title, client_name, tender_number, usd_rate)
	                     VALUES ($1,'itest-client',$2,90) RETURNING id::text`, "itest-bsm-"+tag, "ITEST-BSM-"+tag)
	f.posID = f.scan(`INSERT INTO public.client_positions (tender_id, position_number, work_name)
	                  VALUES ($1::uuid, 1, 'itest-bsm-pos') RETURNING id::text`, f.tenderID)

	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM public.tender_bsm_items WHERE tender_id = $1::uuid`,
			`DELETE FROM public.boq_items WHERE tender_id = $1::uuid`,
			`DELETE FROM public.client_positions WHERE tender_id = $1::uuid`,
			`DELETE FROM public.tenders WHERE id = $1::uuid`,
		} {
			_, _ = pool.Exec(ctx, q, f.tenderID)
		}
		for _, id := range f.mat {
			_, _ = pool.Exec(ctx, `DELETE FROM public.material_names WHERE id = $1::uuid`, id)
		}
		for _, id := range []string{f.dccID, f.dcc2ID, f.dcc3ID} {
			_, _ = pool.Exec(ctx, `DELETE FROM public.detail_cost_categories WHERE id = $1::uuid`, id)
		}
		for _, id := range []string{f.catID, f.cat3ID} {
			_, _ = pool.Exec(ctx, `DELETE FROM public.cost_categories WHERE id = $1::uuid`, id)
		}
	})
	return f
}

// addBoq добавляет материал расчёта; delivery: "в цене" | "не в цене" | "суммой".
func (f *bsmFixture) addBoq(mat string, withCost bool, qty, rate float64, currency, delivery string, deliveryAmount float64, mtype, link string) string {
	f.t.Helper()
	cost := ""
	if withCost {
		cost = f.dccID
	}
	return f.addBoqIn(cost, mat, qty, rate, currency, delivery, deliveryAmount, mtype, link)
}

// addBoqIn — материал расчёта в указанной детализации ("" — без затраты).
func (f *bsmFixture) addBoqIn(cost, mat string, qty, rate float64, currency, delivery string, deliveryAmount float64, mtype, link string) string {
	f.t.Helper()
	var dcc any
	if cost != "" {
		dcc = cost
	}
	var linkArg any
	if link != "" {
		linkArg = link
	}
	return f.scan(`
		INSERT INTO public.boq_items
		  (tender_id, client_position_id, boq_item_type, material_type, material_name_id, quantity, unit_rate,
		   currency_type, delivery_price_type, delivery_amount, detail_cost_category_id, quote_link, total_amount)
		VALUES ($1::uuid,$2::uuid,'мат',$3::public.material_type,$4::uuid,$5,$6,$7::public.currency_type,
		        $8::public.delivery_price_type,$9,$10::uuid,$11,0)
		RETURNING id::text`,
		f.tenderID, f.posID, mtype, f.mat[mat], qty, rate, currency, delivery, deliveryAmount, dcc, linkArg)
}

func (f *bsmFixture) countRows() int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM public.tender_bsm_items WHERE tender_id = $1::uuid`, f.tenderID).Scan(&n); err != nil {
		f.t.Fatalf("count: %v", err)
	}
	return n
}

func bsmFind(t *testing.T, items []repository.TenderBsmItem, matID string, price float64) repository.TenderBsmItem {
	t.Helper()
	for _, it := range items {
		if it.MaterialNameID != nil && *it.MaterialNameID == matID && it.PricePerUnit == price {
			return it
		}
	}
	t.Fatalf("строка (материал %s, цена %v) не найдена среди %d", matID, price, len(items))
	return repository.TenderBsmItem{}
}

func bsmFindByID(t *testing.T, items []repository.TenderBsmItem, id string) (repository.TenderBsmItem, bool) {
	t.Helper()
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return repository.TenderBsmItem{}, false
}

func (f *bsmFixture) quantityOf(id string) *float64 {
	f.t.Helper()
	var q *float64
	if err := f.pool.QueryRow(context.Background(),
		`SELECT quantity::float8 FROM public.tender_bsm_items WHERE id = $1::uuid`, id).Scan(&q); err != nil {
		f.t.Fatalf("quantity: %v", err)
	}
	return q
}

// Область «вся категория» / «детализация» для Refresh.
func bsmCat(id string) TenderBsmRefreshInput { return TenderBsmRefreshInput{CostCategoryID: id} }
func bsmDetail(id string) TenderBsmRefreshInput {
	return TenderBsmRefreshInput{DetailCostCategoryID: id}
}

// List только читает: расчёт есть, а БСМ остаётся пустой.
func TestTenderBsmIntegration_ListDoesNotSeed(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	f.addBoq("m1", true, 20000, 100, "RUB", "в цене", 0, "основн.", "")
	for i := 0; i < 2; i++ {
		items, err := svc.List(ctx, f.tenderID)
		if err != nil || len(items) != 0 || f.countRows() != 0 {
			t.Fatalf("List #%d: %d строк (в таблице %d), err=%v, want 0", i, len(items), f.countRows(), err)
		}
	}
}

func TestTenderBsmIntegration_RefreshEditDelete(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	// Расчёт (всё в одной затрате, суммы > 1 млн): m1 (основная + вспомогательная
	// строки в одну группу — считается только основная), m2 в USD с доставкой 3 %,
	// m2 с доставкой суммой, m3 только вспомогательный (не сеется).
	f.addBoq("m1", true, 20000, 100, "RUB", "в цене", 0, "основн.", "https://q/a")
	f.addBoq("m1", true, 5, 100, "RUB", "в цене", 0, "вспомогат.", "https://q/a")
	f.addBoq("m2", true, 2000, 10, "USD", "не в цене", 0, "основн.", "")
	f.addBoq("m2", true, 30000, 50, "RUB", "суммой", 5, "основн.", "")
	f.addBoq("m3", true, 800000, 9, "RUB", "в цене", 0, "вспомогат.", "")

	res, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	items := res.Items
	if res.Added != 3 || res.Updated != 0 || res.Obsolete != 0 || len(items) != 3 || f.countRows() != 3 {
		t.Fatalf("после Refresh: +%d ~%d -%d, строк %d (в таблице %d), want +3, 3 строки", res.Added, res.Updated, res.Obsolete, len(items), f.countRows())
	}
	for _, it := range items {
		if it.MaterialNameID != nil && *it.MaterialNameID == f.mat["m3"] {
			t.Fatalf("вспомогательный материал m3 попал в БСМ: %+v", it)
		}
		if it.MaterialType != nil && *it.MaterialType == "вспомогат." {
			t.Fatalf("вспомогательная строка в выдаче: %+v", it)
		}
	}
	g1 := bsmFind(t, items, f.mat["m1"], 100)
	if g1.Quantity == nil || *g1.Quantity != 20000 || g1.UsageCount != 1 || g1.IsManual {
		t.Fatalf("группа m1: %+v", g1)
	}
	if g1.MaterialType == nil || *g1.MaterialType != "основн." {
		t.Fatalf("тип группы m1: %v", g1.MaterialType)
	}
	if g1.QuoteLink == nil || *g1.QuoteLink != "https://q/a" {
		t.Fatalf("ссылка группы m1: %v", g1.QuoteLink)
	}
	if g1.UnitCode != "шт" || g1.CategoryOrder == nil || *g1.CategoryOrder != 5 ||
		g1.Location == nil || *g1.Location != "itest-loc" || g1.DetailCostCategoryName == nil || g1.CostCategoryName == nil {
		t.Fatalf("единица/поля затраты: %+v", g1)
	}
	gUSD := bsmFind(t, items, f.mat["m2"], 927) // 10×90 + 3 %
	gSum := bsmFind(t, items, f.mat["m2"], 55)  // 50 + 5
	if gUSD.UsageCount != 1 || gSum.DetailCostCategoryID == nil {
		t.Fatalf("m2: %+v / %+v", gUSD, gSum)
	}

	// ── Повторный Refresh без изменений: 0/0/0.
	if again, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID)); err != nil || again.Added != 0 || again.Updated != 0 ||
		again.Obsolete != 0 || len(again.Items) != 3 || f.countRows() != 3 {
		t.Fatalf("повторный Refresh: %+v, %v", again, err)
	}

	// ── Update: правка цены/имени/ссылки.
	newName, newLink := "  Бетон правленый ", " https://q/edited "
	price := 1000.126
	upd, err := svc.Update(ctx, f.tenderID, gUSD.ID, TenderBsmUpdateInput{Name: &newName, PricePerUnit: &price, QuoteLink: &newLink})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if upd.Name != "Бетон правленый" || upd.PricePerUnit != 1000.13 || upd.QuoteLink == nil || *upd.QuoteLink != "https://q/edited" {
		t.Fatalf("после Update: %+v", upd)
	}
	empty := ""
	if upd, err = svc.Update(ctx, f.tenderID, gUSD.ID, TenderBsmUpdateInput{QuoteLink: &empty}); err != nil || upd.QuoteLink != nil {
		t.Fatalf("очистка ссылки: %+v, %v", upd, err)
	}
	if upd, err = svc.Update(ctx, f.tenderID, gUSD.ID, TenderBsmUpdateInput{QuoteLink: &newLink}); err != nil || upd.QuoteLink == nil {
		t.Fatalf("возврат ссылки: %+v, %v", upd, err)
	}
	if _, err := svc.Update(ctx, f.tenderID, gUSD.ID, TenderBsmUpdateInput{}); !bsmIsValidationErr(err) {
		t.Fatalf("Update без полей: %v", err)
	}
	const noSuchID = "99999999-9999-9999-9999-999999999999"
	if _, err := svc.Update(ctx, f.tenderID, noSuchID, TenderBsmUpdateInput{Name: &newName}); !errors.Is(err, repository.ErrTenderBsmItemNotFound) {
		t.Fatalf("Update несуществующей: %v", err)
	}

	// ── Delete (мягкое): gSum.
	n, err := svc.Delete(ctx, f.tenderID, []string{gSum.ID})
	if err != nil || n != 1 {
		t.Fatalf("Delete: %d, %v", n, err)
	}
	if n, err = svc.Delete(ctx, f.tenderID, []string{gSum.ID}); err != nil || n != 0 {
		t.Fatalf("повторный Delete: %d, %v", n, err)
	}
	if _, err := svc.Update(ctx, f.tenderID, gSum.ID, TenderBsmUpdateInput{Name: &newName}); !errors.Is(err, repository.ErrTenderBsmItemNotFound) {
		t.Fatalf("Update удалённой: %v", err)
	}
	if items, err = svc.List(ctx, f.tenderID); err != nil || len(items) != 2 || f.countRows() != 3 {
		t.Fatalf("после Delete живых %d (в таблице %d), err=%v", len(items), f.countRows(), err)
	}

	// ── Refresh: удалённая не воскресла, правки целы.
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh 1: %v", err)
	}
	if res.Added != 0 || res.Updated != 0 || res.Obsolete != 0 || len(res.Items) != 2 {
		t.Fatalf("Refresh без изменений: +%d ~%d -%d, строк %d", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}

	// ── Расчёт изменился: новая группа m3 (> 1 млн) и другое количество у m1.
	idF := f.addBoq("m3", true, 200000, 7, "RUB", "в цене", 0, "основн.", "")
	f.exec(`UPDATE public.boq_items SET quantity = 30000 WHERE tender_id = $1::uuid AND material_name_id = $2::uuid AND quantity = 20000`,
		f.tenderID, f.mat["m1"])
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh 2: %v", err)
	}
	if res.Added != 1 || res.Updated != 1 || res.Obsolete != 0 {
		t.Fatalf("Refresh 2: +%d ~%d -%d, want +1 ~1 -0", res.Added, res.Updated, res.Obsolete)
	}
	if len(res.Items) != 3 {
		t.Fatalf("после Refresh 2 строк %d, want 3 (удалённая не воскресла)", len(res.Items))
	}
	if _, ok := bsmFindByID(t, res.Items, gSum.ID); ok {
		t.Fatalf("удалённая строка воскресла")
	}
	g1b, _ := bsmFindByID(t, res.Items, g1.ID)
	if g1b.Quantity == nil || *g1b.Quantity != 30000 {
		t.Fatalf("количество m1 после Refresh: %v", g1b.Quantity)
	}
	edited, _ := bsmFindByID(t, res.Items, gUSD.ID)
	if edited.Name != "Бетон правленый" || edited.PricePerUnit != 1000.13 || edited.QuoteLink == nil {
		t.Fatalf("правки пользователя потеряны: %+v", edited)
	}
	if res2, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID)); err != nil || res2.Added != 0 || res2.Updated != 0 || res2.Obsolete != 0 {
		t.Fatalf("повторный Refresh: %+v, %v", res2, err)
	}

	// ── Строка расчёта исчезла → obsolete, строка остаётся с нулями.
	f.exec(`DELETE FROM public.boq_items WHERE id = $1::uuid`, idF)
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh 3: %v", err)
	}
	if res.Added != 0 || res.Obsolete != 1 || len(res.Items) != 3 {
		t.Fatalf("Refresh 3: +%d ~%d -%d, строк %d, want obsolete 1, строк 3", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}
	g3 := bsmFind(t, res.Items, f.mat["m3"], 7)
	if g3.Quantity == nil || *g3.Quantity != 0 || g3.UsageCount != 0 {
		t.Fatalf("выпавшая группа: %+v", g3)
	}
	if res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID)); err != nil || res.Obsolete != 0 {
		t.Fatalf("повторный Refresh после obsolete: %+v, %v", res, err)
	}

	// ── Расчёт опустел совсем (пустой набор ключей) → выпавшими станут все живые с количеством.
	f.exec(`DELETE FROM public.boq_items WHERE tender_id = $1::uuid`, f.tenderID)
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh 4: %v", err)
	}
	if res.Obsolete != 2 || res.Added != 0 || len(res.Items) != 3 {
		t.Fatalf("Refresh при пустом расчёте: +%d ~%d -%d, строк %d, want obsolete 2", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}
}

// Область «Обновить из расчёта»: категория / детализация, детализация главнее,
// порог «строго больше 1 млн» только для новых ключей.
func TestTenderBsmIntegration_RefreshScopeAndThreshold(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	// dcc1: m1 2 млн (добавится), m2 ровно 1 млн (нет), m2 по другой цене 1 000 100 (да).
	// dcc2 (та же категория): m3 1,5 млн. dcc3 (другая категория): m3 по другой цене 3 млн.
	f.addBoqIn(f.dccID, "m1", 20000, 100, "RUB", "в цене", 0, "основн.", "")
	f.addBoqIn(f.dccID, "m2", 10000, 100, "RUB", "в цене", 0, "основн.", "")
	f.addBoqIn(f.dccID, "m2", 10000, 100.01, "RUB", "в цене", 0, "основн.", "")
	f.addBoqIn(f.dcc2ID, "m3", 30000, 50, "RUB", "в цене", 0, "основн.", "")
	f.addBoqIn(f.dcc3ID, "m3", 30000, 100, "RUB", "в цене", 0, "основн.", "")

	// Пустая область и неверный UUID — валидация, ничего не пишется.
	if _, err := svc.Refresh(ctx, f.tenderID, TenderBsmRefreshInput{}); !bsmIsValidationErr(err) {
		t.Fatalf("без области: %v", err)
	}
	if _, err := svc.Refresh(ctx, f.tenderID, bsmCat("zzz")); !bsmIsValidationErr(err) {
		t.Fatalf("неверный UUID: %v", err)
	}

	// Переданы оба: категория dcc1 и детализация dcc2 → работает детализация dcc2.
	res, err := svc.Refresh(ctx, f.tenderID, TenderBsmRefreshInput{CostCategoryID: f.catID, DetailCostCategoryID: f.dcc2ID})
	if err != nil || res.Added != 1 || len(res.Items) != 1 || res.Items[0].DetailCostCategoryID == nil || *res.Items[0].DetailCostCategoryID != f.dcc2ID {
		t.Fatalf("оба id: %+v, %v", res, err)
	}

	// Категория: dcc1 и dcc2, но не dcc3; m2 ровно на пороге не вставляется.
	res, err = svc.Refresh(ctx, f.tenderID, bsmCat(f.catID))
	if err != nil {
		t.Fatalf("Refresh категории: %v", err)
	}
	if res.Added != 2 || res.Updated != 0 || res.Obsolete != 0 || len(res.Items) != 3 || f.countRows() != 3 {
		t.Fatalf("категория: +%d ~%d -%d, строк %d (в таблице %d), want +2, 3 строки", res.Added, res.Updated, res.Obsolete, len(res.Items), f.countRows())
	}
	bsmFind(t, res.Items, f.mat["m1"], 100)
	bsmFind(t, res.Items, f.mat["m2"], 100.01)
	for _, it := range res.Items {
		if it.PricePerUnit == 100 && it.MaterialNameID != nil && *it.MaterialNameID == f.mat["m2"] {
			t.Fatalf("группа ровно на пороге не должна вставляться: %+v", it)
		}
		if it.DetailCostCategoryID != nil && *it.DetailCostCategoryID == f.dcc3ID {
			t.Fatalf("строка чужой категории: %+v", it)
		}
	}

	// Существующий ключ ниже порога обновляется (количество 20000 → 5: сумма 500).
	f.exec(`UPDATE public.boq_items SET quantity = 5 WHERE tender_id = $1::uuid AND material_name_id = $2::uuid`, f.tenderID, f.mat["m1"])
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh ниже порога: %v", err)
	}
	g1 := bsmFind(t, res.Items, f.mat["m1"], 100)
	if res.Added != 0 || res.Updated != 1 || res.Obsolete != 0 || g1.Quantity == nil || *g1.Quantity != 5 {
		t.Fatalf("существующий ниже порога: +%d ~%d -%d, qty=%v", res.Added, res.Updated, res.Obsolete, g1.Quantity)
	}

	// Детализация dcc3 добавляет только свои группы.
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dcc3ID))
	if err != nil || res.Added != 1 || len(res.Items) != 4 {
		t.Fatalf("Refresh dcc3: %+v, %v", res, err)
	}
	g3 := bsmFind(t, res.Items, f.mat["m3"], 100)

	// Выпавшие — только в своей затрате. Убираем расчёт dcc1 и dcc3, обновляем dcc1:
	// обнулятся строки dcc1 (m1 ниже порога и m2 100.01), строки dcc2 и dcc3 не тронуты.
	g2 := bsmFind(t, res.Items, f.mat["m3"], 50)
	f.exec(`DELETE FROM public.boq_items WHERE tender_id = $1::uuid AND detail_cost_category_id IN ($2::uuid, $3::uuid)`,
		f.tenderID, f.dccID, f.dcc3ID)
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh выпавших: %v", err)
	}
	if res.Obsolete != 2 || res.Added != 0 || res.Updated != 0 {
		t.Fatalf("выпавшие dcc1: +%d ~%d -%d, want -2", res.Added, res.Updated, res.Obsolete)
	}
	if q := f.quantityOf(g2.ID); q == nil || *q != 30000 {
		t.Fatalf("строка dcc2 тронута: %v", q)
	}
	if q := f.quantityOf(g3.ID); q == nil || *q != 30000 {
		t.Fatalf("строка dcc3 тронута: %v", q)
	}
	// Обновление категории (dcc1+dcc2): dcc2 по-прежнему в расчёте, dcc3 вне области.
	res, err = svc.Refresh(ctx, f.tenderID, bsmCat(f.catID))
	if err != nil || res.Obsolete != 0 || res.Added != 0 || res.Updated != 0 {
		t.Fatalf("Refresh категории после выпадения: %+v, %v", res, err)
	}
	// Ключ, который есть в расчёте, но ниже порога, не «выпавший»: m3/dcc2 ужимаем до суммы 50.
	f.exec(`UPDATE public.boq_items SET quantity = 1 WHERE tender_id = $1::uuid AND detail_cost_category_id = $2::uuid`, f.tenderID, f.dcc2ID)
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dcc2ID))
	if err != nil || res.Obsolete != 0 || res.Updated != 1 {
		t.Fatalf("ключ ниже порога: +%d ~%d -%d, err=%v, want ~1 -0", res.Added, res.Updated, res.Obsolete, err)
	}
	if q := f.quantityOf(g2.ID); q == nil || *q != 1 {
		t.Fatalf("количество dcc2: %v", q)
	}
}

// Ранее посеянные вспомогательные строки не отдаются и не входят в счётчики Refresh;
// ручные строки видны; вспомогательные материалы расчёта не сеются.
func TestTenderBsmIntegration_AuxHidden(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	// «Старая» вспомогательная строка той же затраты и ручная.
	// Ключ настоящего формата: иначе строку отсёк бы отбор по затрате, а не по типу.
	auxKey := f.mat["m1"] + "|" + f.dccID + "|шт|1000"
	f.exec(`INSERT INTO public.tender_bsm_items
	          (tender_id, seed_key, material_name_id, detail_cost_category_id, material_type, name, unit_code, quantity, price_per_unit, usage_count)
	        VALUES ($1::uuid, $4, $2::uuid, $3::uuid, 'вспомогат.', 'Старая вспомогательная', 'шт', 3, 10, 1)`,
		f.tenderID, f.mat["m1"], f.dccID, auxKey)
	manual, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Ручная", UnitCode: "шт", PricePerUnit: 5})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	f.addBoq("m2", true, 400000, 20, "RUB", "в цене", 0, "вспомогат.", "")

	items, err := svc.List(ctx, f.tenderID)
	if err != nil || len(items) != 1 || items[0].ID != manual.ID {
		t.Fatalf("List: %+v, err=%v, want только ручную строку", items, err)
	}
	res, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if res.Added != 0 || res.Updated != 0 || res.Obsolete != 0 || len(res.Items) != 1 || res.Items[0].ID != manual.ID {
		t.Fatalf("Refresh: +%d ~%d -%d, строк %d, want 0/0/0 и только ручная", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}
	var q float64
	if err := f.pool.QueryRow(ctx, `SELECT quantity::float8 FROM public.tender_bsm_items
	                                WHERE tender_id = $1::uuid AND seed_key = $2`, f.tenderID, auxKey).Scan(&q); err != nil || q != 3 {
		t.Fatalf("старая вспомогательная строка не должна меняться: q=%v err=%v", q, err)
	}
	if n := f.countRows(); n != 2 {
		t.Fatalf("в таблице %d строк, want 2 (вспомогательный материал расчёта не сеется)", n)
	}
}

func TestTenderBsmIntegration_CreateManual(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	withCost, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{
		Name: " Ручной материал ", UnitCode: "кг", PricePerUnit: 12.345, QuoteLink: " https://m/1 ", DetailCostCategoryID: f.dccID,
	})
	if err != nil {
		t.Fatalf("Create с затратой: %v", err)
	}
	if !withCost.IsManual || withCost.Quantity != nil || withCost.UsageCount != 0 || withCost.Name != "Ручной материал" ||
		withCost.PricePerUnit != 12.35 || withCost.DetailCostCategoryID == nil || withCost.Location == nil ||
		withCost.QuoteLink == nil || *withCost.QuoteLink != "https://m/1" || withCost.MaterialType != nil {
		t.Fatalf("ручная строка с затратой: %+v", withCost)
	}
	noCost, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Без затраты", UnitCode: "шт", PricePerUnit: 1})
	if err != nil || noCost.DetailCostCategoryID != nil || noCost.CostCategoryName != nil || noCost.QuoteLink != nil {
		t.Fatalf("ручная строка без затраты: %+v, %v", noCost, err)
	}

	if _, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{
		Name: "x", UnitCode: "шт", DetailCostCategoryID: "99999999-9999-9999-9999-999999999999",
	}); !errors.Is(err, repository.ErrTenderBsmCostNotFound) {
		t.Fatalf("несуществующая затрата: %v", err)
	}
	if _, err := svc.Create(ctx, "99999999-9999-9999-9999-999999999999", TenderBsmCreateInput{Name: "x", UnitCode: "шт"}); !errors.Is(err, repository.ErrTenderBsmTenderNotFound) {
		t.Fatalf("несуществующий тендер: %v", err)
	}
	if _, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "", UnitCode: "шт"}); !bsmIsValidationErr(err) {
		t.Fatalf("пустое имя: %v", err)
	}

	// Ручные строки не мешают List; Refresh по затрате добирает группы расчёта.
	f.addBoq("m1", true, 20000, 100, "RUB", "в цене", 0, "основн.", "")
	items, err := svc.List(ctx, f.tenderID)
	if err != nil || len(items) != 2 {
		t.Fatalf("List после ручных строк: %d, %v", len(items), err)
	}
	res, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil || res.Added != 1 || len(res.Items) != 3 {
		t.Fatalf("Refresh: %+v, %v", res, err)
	}
	// Ручные строки не считаются «выпавшими из расчёта».
	if res.Obsolete != 0 {
		t.Fatalf("ручные строки обнулены: obsolete=%d", res.Obsolete)
	}
}

func bsmImpIn(cost string, rows ...TenderBsmImportRowInput) TenderBsmImportInput {
	return TenderBsmImportInput{Rows: rows, DetailCostCategoryID: cost}
}

func TestTenderBsmIntegration_Import(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	mk := func(name, unit string, price float64, link string) *repository.TenderBsmItem {
		it, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: name, UnitCode: unit, PricePerUnit: price, QuoteLink: link})
		if err != nil {
			t.Fatalf("Create %q: %v", name, err)
		}
		return it
	}
	arm := mk("Арматура А500С", "т", 100, "")
	same := mk("Профиль 60х27", "м", 50, "https://p")
	cab1, cab2 := mk("Кабель ВВГ", "м", 10, ""), mk("кабель ввг.", "м", 20, "")
	gone := mk("Удалённая позиция", "шт", 1, "")
	if _, err := svc.Delete(ctx, f.tenderID, []string{gone.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Вспомогательная строка не видна импорту: совпадение по имени не ищется.
	f.exec(`INSERT INTO public.tender_bsm_items
	          (tender_id, seed_key, material_type, name, unit_code, quantity, price_per_unit, usage_count)
	        VALUES ($1::uuid, 'legacy-aux', 'вспомогат.', 'Скрытый материал', 'шт', 3, 10, 1)`, f.tenderID)

	res, err := svc.Import(ctx, f.tenderID, bsmImpIn(f.dccID,
		bsmImpRow("арматура a500c", "кг", 150.5, "https://arm"), // латиница → обновить цену, ед., ссылку
		bsmImpRow("Профиль 60x27", "", 50, ""),                  // × / x, пустые ед. и ссылка не затирают → без изменений
		bsmImpRow("КАБЕЛЬ ВВГ", "", 20, ""),                     // две строки БСМ: у одной цена та же, у другой нет
		bsmImpRow("Новый материал", "шт", 10, "https://new"),    // добавить
		bsmImpRow("новый  материал.", "кг", 99, ""),             // дубль в файле
		bsmImpRow("Без единицы", "", 10, ""),                    // новое без ед. → skipped
		bsmImpRow("Удалённая позиция", "шт", 7, ""),             // удалённая не совпадает → добавить
		bsmImpRow("Скрытый материал", "шт", 7, ""),              // вспомогательная не видна → добавить
		bsmImpRow(" . , ", "шт", 7, ""),                         // пустой ключ → skipped
	))
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if res.Added != 3 || res.Updated != 2 || res.Unchanged != 2 || res.Skipped != 2 || res.Duplicates != 1 {
		t.Fatalf("счётчики: %+v", res)
	}
	if len(res.Items) != 7 { // 4 живых ручных + 3 новых
		t.Fatalf("видимых строк %d, want 7", len(res.Items))
	}
	a, _ := bsmFindByID(t, res.Items, arm.ID)
	if a.Name != "Арматура А500С" || a.PricePerUnit != 150.5 || a.UnitCode != "кг" || a.QuoteLink == nil || *a.QuoteLink != "https://arm" {
		t.Fatalf("арматура: %+v", a)
	}
	if !a.UpdatedAt.After(arm.UpdatedAt) {
		t.Fatalf("updated_at не обновлён")
	}
	s, _ := bsmFindByID(t, res.Items, same.ID)
	if s.UnitCode != "м" || s.QuoteLink == nil || *s.QuoteLink != "https://p" || !s.UpdatedAt.Equal(same.UpdatedAt) {
		t.Fatalf("профиль без изменений: %+v", s)
	}
	c1, _ := bsmFindByID(t, res.Items, cab1.ID)
	c2, _ := bsmFindByID(t, res.Items, cab2.ID)
	if c1.PricePerUnit != 20 || c2.PricePerUnit != 20 || c2.Name != "кабель ввг." || !c2.UpdatedAt.Equal(cab2.UpdatedAt) {
		t.Fatalf("кабели: %+v / %+v", c1, c2)
	}
	var added int
	for _, it := range res.Items {
		switch it.Name {
		case "Новый материал", "Удалённая позиция", "Скрытый материал":
			added++
			if !it.IsManual || it.Quantity != nil || it.UsageCount != 0 || it.MaterialType != nil ||
				it.DetailCostCategoryID == nil || *it.DetailCostCategoryID != f.dccID {
				t.Fatalf("новая строка: %+v", it)
			}
		}
	}
	if added != 3 {
		t.Fatalf("новых строк в выдаче %d, want 3", added)
	}

	// Повторный импорт того же файла: новых нет (они теперь совпадают), все без изменений.
	res, err = svc.Import(ctx, f.tenderID, bsmImpIn("",
		bsmImpRow("арматура a500c", "кг", 150.5, "https://arm"),
		bsmImpRow("Новый материал", "шт", 10, "https://new"),
	))
	if err != nil || res.Added != 0 || res.Updated != 0 || res.Unchanged != 2 || len(res.Items) != 7 {
		t.Fatalf("повторный Import: %+v, %v", res, err)
	}

	// Несуществующая затрата — 400, транзакция откатывается целиком (обновления тоже).
	if _, err := svc.Import(ctx, f.tenderID, bsmImpIn("99999999-9999-9999-9999-999999999999",
		bsmImpRow("арматура a500c", "кг", 1, ""),
		bsmImpRow("Совсем новая", "шт", 1, ""),
	)); !errors.Is(err, repository.ErrTenderBsmCostNotFound) {
		t.Fatalf("несуществующая затрата: %v", err)
	}
	if items, err := svc.List(ctx, f.tenderID); err != nil || len(items) != 7 {
		t.Fatalf("после отката: %d, %v", len(items), err)
	} else if a, _ := bsmFindByID(t, items, arm.ID); a.PricePerUnit != 150.5 {
		t.Fatalf("обновление не откатилось: %+v", a)
	}

	// Валидация и 404.
	if _, err := svc.Import(ctx, f.tenderID, bsmImpIn("", bsmImpRow("", "шт", 1, ""))); !bsmIsValidationErr(err) {
		t.Fatalf("пустое имя: %v", err)
	}
	if _, err := svc.Import(ctx, "99999999-9999-9999-9999-999999999999", bsmImpIn("", bsmImpRow("x", "шт", 1, ""))); !errors.Is(err, repository.ErrTenderBsmTenderNotFound) {
		t.Fatalf("несуществующий тендер: %v", err)
	}
}

func TestTenderBsmIntegration_UnknownTenderAndForeignItem(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	const noSuchTender = "99999999-9999-9999-9999-999999999999"
	if _, err := svc.List(ctx, noSuchTender); !errors.Is(err, repository.ErrTenderBsmTenderNotFound) {
		t.Fatalf("List чужого тендера: %v", err)
	}
	if _, err := svc.Refresh(ctx, noSuchTender, bsmDetail(f.dccID)); !errors.Is(err, repository.ErrTenderBsmTenderNotFound) {
		t.Fatalf("Refresh несуществующего тендера: %v", err)
	}

	item, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Своя", UnitCode: "шт", PricePerUnit: 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	name := "Чужая правка"
	if _, err := svc.Update(ctx, noSuchTender, item.ID, TenderBsmUpdateInput{Name: &name}); !errors.Is(err, repository.ErrTenderBsmItemNotFound) {
		t.Fatalf("Update строки через чужой тендер: %v", err)
	}
	if n, err := svc.Delete(ctx, noSuchTender, []string{item.ID}); err != nil || n != 0 {
		t.Fatalf("Delete строки через чужой тендер: %d, %v", n, err)
	}
	if items, err := svc.List(ctx, f.tenderID); err != nil || len(items) != 1 {
		t.Fatalf("строка должна остаться: %d, %v", len(items), err)
	}
}

// Одно наименование и цена в двух детализациях одной категории: «Обновить из расчёта»
// категории вставляет одну строку (с большей суммой) и считает дубль; повторное
// обновление и обновление соседней детализации дублей не плодят.
func TestTenderBsmIntegration_RefreshSkipsDuplicates(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	f.addBoqIn(f.dccID, "m1", 12000, 100, "RUB", "в цене", 0, "основн.", "")
	f.addBoqIn(f.dcc2ID, "m1", 20000, 100, "RUB", "в цене", 0, "основн.", "")

	res, err := svc.Refresh(ctx, f.tenderID, bsmCat(f.catID))
	if err != nil || res.Added != 1 || res.Duplicates != 1 || len(res.Items) != 1 {
		t.Fatalf("категория: %+v, %v, want +1, дублей 1", res, err)
	}
	if res.Items[0].DetailCostCategoryID == nil || *res.Items[0].DetailCostCategoryID != f.dcc2ID ||
		res.Items[0].Quantity == nil || *res.Items[0].Quantity != 20000 {
		t.Fatalf("остаться должна строка с большей суммой: %+v", res.Items[0])
	}

	// Соседняя детализация: ключ уже занят видимой строкой — дубль, строка не вставляется.
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil || res.Added != 0 || res.Duplicates != 1 || len(res.Items) != 1 || f.countRows() != 1 {
		t.Fatalf("детализация 1: %+v, %v, want +0, дублей 1", res, err)
	}

	// Повтор по детализации с уже существующим ключом: обычное обновление, дублей нет.
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dcc2ID))
	if err != nil || res.Added != 0 || res.Updated != 0 || res.Duplicates != 0 {
		t.Fatalf("повтор: %+v, %v, want 0/0/0", res, err)
	}
}

// Ручная смена затраты посеянной строки: «выпавшие» отбираются по исходной затрате
// из seed_key, а не по колонке detail_cost_category_id.
func TestTenderBsmIntegration_ChangeCost(t *testing.T) {
	// A — f.dccID (категория catID), B — f.dcc3ID (категория cat3ID).
	for _, byCategory := range []bool{false, true} {
		name := "детализация"
		if byCategory {
			name = "категория"
		}
		t.Run(name, func(t *testing.T) {
			f := newBsmFixture(t)
			ctx := context.Background()
			svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))
			scopeA, scopeB := bsmDetail(f.dccID), bsmDetail(f.dcc3ID)
			if byCategory {
				scopeA, scopeB = bsmCat(f.catID), bsmCat(f.cat3ID)
			}
			setCost := func(itemID string, cost *string) (*repository.TenderBsmItem, error) {
				return svc.Update(ctx, f.tenderID, itemID,
					TenderBsmUpdateInput{DetailCostCategoryID: TenderBsmOptUUID{Set: true, Value: cost}})
			}

			boqID := f.addBoq("m1", true, 20000, 100, "RUB", "в цене", 0, "основн.", "")
			res, err := svc.Refresh(ctx, f.tenderID, scopeA)
			if err != nil || res.Added != 1 || len(res.Items) != 1 {
				t.Fatalf("посев A: %+v, %v", res, err)
			}
			before := res.Items[0]
			if before.CostCategoryName == nil || before.DetailCostCategoryName == nil {
				t.Fatalf("затрата посеянной строки: %+v", before)
			}

			moved, err := setCost(before.ID, &f.dcc3ID)
			if err != nil {
				t.Fatalf("смена затраты: %v", err)
			}
			if moved.DetailCostCategoryID == nil || *moved.DetailCostCategoryID != f.dcc3ID ||
				moved.CostCategoryName == nil || *moved.CostCategoryName == *before.CostCategoryName ||
				moved.DetailCostCategoryName == nil || *moved.DetailCostCategoryName == *before.DetailCostCategoryName ||
				moved.Location == nil || *moved.Location != "itest-loc3" || moved.IsManual {
				t.Fatalf("после смены затраты: %+v", moved)
			}

			// Обновление B (в расчёте B этой строки нет) количество не обнуляет.
			res, err = svc.Refresh(ctx, f.tenderID, scopeB)
			if err != nil || res.Obsolete != 0 || res.Added != 0 || res.Updated != 0 {
				t.Fatalf("Refresh B: %+v, %v", res, err)
			}
			if q := f.quantityOf(before.ID); q == nil || *q != 20000 {
				t.Fatalf("Refresh B обнулил количество: %v", q)
			}

			// Обновление A освежает количество; затрата остаётся B, дубль не сеется.
			f.exec(`UPDATE public.boq_items SET quantity = 30000 WHERE id = $1::uuid`, boqID)
			res, err = svc.Refresh(ctx, f.tenderID, scopeA)
			if err != nil || res.Updated != 1 || res.Added != 0 || res.Obsolete != 0 || f.countRows() != 1 {
				t.Fatalf("Refresh A: %+v (в таблице %d), %v", res, f.countRows(), err)
			}
			got, ok := bsmFindByID(t, res.Items, before.ID)
			if !ok || got.Quantity == nil || *got.Quantity != 30000 ||
				got.DetailCostCategoryID == nil || *got.DetailCostCategoryID != f.dcc3ID {
				t.Fatalf("после Refresh A: %+v", got)
			}

			// Материал удалён из расчёта: обновление A обнуляет количество, B — по-прежнему нет.
			f.exec(`DELETE FROM public.boq_items WHERE id = $1::uuid`, boqID)
			if res, err = svc.Refresh(ctx, f.tenderID, scopeB); err != nil || res.Obsolete != 0 {
				t.Fatalf("Refresh B после удаления: %+v, %v", res, err)
			}
			res, err = svc.Refresh(ctx, f.tenderID, scopeA)
			if err != nil || res.Obsolete != 1 || res.Added != 0 || res.Updated != 0 {
				t.Fatalf("Refresh A после удаления: %+v, %v", res, err)
			}
			if q := f.quantityOf(before.ID); q == nil || *q != 0 {
				t.Fatalf("количество выпавшей строки: %v", q)
			}

			// Снятие затраты через null.
			cleared, err := setCost(before.ID, nil)
			if err != nil || cleared.DetailCostCategoryID != nil || cleared.CostCategoryName != nil ||
				cleared.DetailCostCategoryName != nil {
				t.Fatalf("снятие затраты: %+v, %v", cleared, err)
			}

			// Несуществующая затрата.
			noSuch := "99999999-9999-9999-9999-999999999999"
			if _, err := setCost(before.ID, &noSuch); !errors.Is(err, repository.ErrTenderBsmCostNotFound) {
				t.Fatalf("несуществующая затрата: %v", err)
			}
		})
	}
}

func bsmImpCost(name string, price float64, costs ...string) TenderBsmImportRowInput {
	r := bsmImpRow(name, "шт", price, "")
	r.DetailCostCategoryIDs = costs
	return r
}

// Затрата из файла: UPDATE существующей строки, INSERT своей и общей затраты,
// несуществующая затрата откатывает транзакцию.
func TestTenderBsmIntegration_ImportCosts(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	bare, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Без затраты", UnitCode: "шт", PricePerUnit: 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	res, err := svc.Import(ctx, f.tenderID, bsmImpIn(f.dccID,
		bsmImpCost("без затраты", 1, f.dcc2ID), // UPDATE: ставим затрату
		bsmImpCost("Со своей", 5, f.dcc3ID),    // INSERT: своя затрата
		bsmImpCost("С общей", 6),               // INSERT: затрата по умолчанию
	))
	if err != nil || res.Added != 2 || res.Updated != 1 || len(res.Items) != 3 {
		t.Fatalf("Import: %+v, %v", res, err)
	}
	want := map[string]string{"Без затраты": f.dcc2ID, "Со своей": f.dcc3ID, "С общей": f.dccID}
	for _, it := range res.Items {
		if derefStr(it.DetailCostCategoryID) != want[it.Name] {
			t.Fatalf("затрата %q: %v, want %s", it.Name, derefStr(it.DetailCostCategoryID), want[it.Name])
		}
	}

	// Повтор без общей затраты: всё на месте, изменений нет.
	res, err = svc.Import(ctx, f.tenderID, bsmImpIn("",
		bsmImpCost("без затраты", 1, f.dcc2ID), bsmImpCost("Со своей", 5, f.dcc3ID), bsmImpCost("С общей", 6)))
	if err != nil || res.Added != 0 || res.Updated != 0 || res.Unchanged != 3 {
		t.Fatalf("повторный Import: %+v, %v", res, err)
	}

	// UPDATE без смены затраты: обе локации получают цену, затраты остаются прежними.
	for _, cost := range []string{f.dccID, f.dcc2ID} {
		if _, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{
			Name: "Две локации", UnitCode: "шт", PricePerUnit: 3, DetailCostCategoryID: cost,
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	res, err = svc.Import(ctx, f.tenderID, bsmImpIn(f.dcc3ID, bsmImpCost("Две локации", 4, f.dccID, f.dcc2ID)))
	if err != nil || res.Added != 0 || res.Updated != 2 {
		t.Fatalf("две локации: %+v, %v", res, err)
	}
	kept := map[string]float64{}
	for _, it := range res.Items {
		if it.Name == "Две локации" {
			kept[derefStr(it.DetailCostCategoryID)] = it.PricePerUnit
		}
	}
	if len(kept) != 2 || kept[f.dccID] != 4 || kept[f.dcc2ID] != 4 {
		t.Fatalf("две локации, затраты и цены: %v", kept)
	}

	const noSuch = "99999999-9999-9999-9999-999999999999"
	// INSERT с несуществующей затратой: обновление той же транзакции откатывается.
	if _, err := svc.Import(ctx, f.tenderID, bsmImpIn("",
		bsmImpCost("без затраты", 100), bsmImpCost("Новая", 1, noSuch),
	)); !errors.Is(err, repository.ErrTenderBsmCostNotFound) {
		t.Fatalf("несуществующая затрата (INSERT): %v", err)
	}
	// UPDATE: строке без затраты ставится несуществующая.
	free, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Свободная", UnitCode: "шт", PricePerUnit: 2})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Import(ctx, f.tenderID, bsmImpIn("", bsmImpCost("Свободная", 2, noSuch))); !errors.Is(err, repository.ErrTenderBsmCostNotFound) {
		t.Fatalf("несуществующая затрата (UPDATE): %v", err)
	}
	items, err := svc.List(ctx, f.tenderID)
	if err != nil || len(items) != 6 {
		t.Fatalf("после отката: %d, %v", len(items), err)
	}
	b, _ := bsmFindByID(t, items, bare.ID)
	fr, _ := bsmFindByID(t, items, free.ID)
	if b.PricePerUnit != 1 || fr.DetailCostCategoryID != nil {
		t.Fatalf("откат: %+v / %+v", b, fr)
	}
}

// Ссылка на КП появилась в расчёте после посева: «Обновить из расчёта» дозаполняет
// пустую ссылку и не трогает введённую вручную.
func TestTenderBsmIntegration_RefreshFillsLinks(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	f.addBoq("m1", true, 20000, 100, "RUB", "в цене", 0, "основн.", "")
	f.addBoq("m2", true, 20000, 200, "RUB", "в цене", 0, "основн.", "")
	res, err := svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil || res.Added != 2 || res.LinksFilled != 0 {
		t.Fatalf("посев: %+v, %v", res, err)
	}
	g1 := bsmFind(t, res.Items, f.mat["m1"], 100)
	g2 := bsmFind(t, res.Items, f.mat["m2"], 200)
	manual := "https://manual"
	if _, err := svc.Update(ctx, f.tenderID, g2.ID, TenderBsmUpdateInput{QuoteLink: &manual}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	f.exec(`UPDATE public.boq_items SET quote_link = 'https://kp/new' WHERE tender_id = $1::uuid`, f.tenderID)
	res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID))
	if err != nil || res.LinksFilled != 1 || res.Added != 0 || res.Updated != 0 {
		t.Fatalf("Refresh: %+v, %v, want links_filled=1", res, err)
	}
	a, _ := bsmFindByID(t, res.Items, g1.ID)
	b, _ := bsmFindByID(t, res.Items, g2.ID)
	if derefStr(a.QuoteLink) != "https://kp/new" || !a.UpdatedAt.After(g1.UpdatedAt) || derefStr(b.QuoteLink) != manual {
		t.Fatalf("ссылки: %v / %v", derefStr(a.QuoteLink), derefStr(b.QuoteLink))
	}
	if res, err = svc.Refresh(ctx, f.tenderID, bsmDetail(f.dccID)); err != nil || res.LinksFilled != 0 {
		t.Fatalf("повторный Refresh: %+v, %v", res, err)
	}
}
