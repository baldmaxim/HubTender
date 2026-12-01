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

// БСМ на реальной БД (посев, обновление из расчёта, правки). Только изолированная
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
	dccID    string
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
	catID := f.scan(`INSERT INTO public.cost_categories (name, unit) VALUES ($1,'м2') RETURNING id::text`, "itest-bsm-cat-"+tag)
	f.dccID = f.scan(`INSERT INTO public.detail_cost_categories (cost_category_id, location, name, unit, order_num)
	                  VALUES ($1::uuid,'itest-loc',$2,'м2',5) RETURNING id::text`, catID, "itest-bsm-dcc-"+tag)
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
		_, _ = pool.Exec(ctx, `DELETE FROM public.detail_cost_categories WHERE id = $1::uuid`, f.dccID)
		_, _ = pool.Exec(ctx, `DELETE FROM public.cost_categories WHERE id = $1::uuid`, catID)
	})
	return f
}

// addBoq добавляет материал расчёта; delivery: "в цене" | "не в цене" | "суммой".
func (f *bsmFixture) addBoq(mat string, withCost bool, qty, rate float64, currency, delivery string, deliveryAmount float64, mtype, link string) string {
	f.t.Helper()
	var dcc any
	if withCost {
		dcc = f.dccID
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

func TestTenderBsmIntegration_SeedRefreshEditDelete(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	// Расчёт: m1 (основная + вспомогательная строки в одну группу — считается только основная),
	// m2 в USD с доставкой 3 %, m2 с доставкой суммой, m3 только вспомогательный (не сеется).
	f.addBoq("m1", true, 10, 100, "RUB", "в цене", 0, "основн.", "https://q/a")
	f.addBoq("m1", true, 5, 100, "RUB", "в цене", 0, "вспомогат.", "https://q/a")
	f.addBoq("m2", true, 2, 10, "USD", "не в цене", 0, "основн.", "")
	f.addBoq("m2", false, 3, 50, "RUB", "суммой", 5, "основн.", "")
	f.addBoq("m3", true, 8, 9, "RUB", "в цене", 0, "вспомогат.", "")

	// ── Первый List засевает; повторный — нет.
	items, err := svc.List(ctx, f.tenderID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 3 || f.countRows() != 3 {
		t.Fatalf("после посева строк = %d (в таблице %d), want 3", len(items), f.countRows())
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
	if g1.Quantity == nil || *g1.Quantity != 10 || g1.UsageCount != 1 || g1.IsManual {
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
	if gUSD.UsageCount != 1 || gSum.DetailCostCategoryID != nil || gSum.CategoryOrder != nil {
		t.Fatalf("m2: %+v / %+v", gUSD, gSum)
	}
	// Строки без затраты — в конце списка (NULLS LAST).
	if items[len(items)-1].ID != gSum.ID {
		t.Fatalf("строка без затраты должна быть последней")
	}

	again, err := svc.List(ctx, f.tenderID)
	if err != nil || len(again) != 3 || f.countRows() != 3 {
		t.Fatalf("повторный List: %d строк (в таблице %d), err=%v", len(again), f.countRows(), err)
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

	// ── Refresh без изменений в расчёте: 0/0/0, удалённая не воскресла, правки целы.
	res, err := svc.Refresh(ctx, f.tenderID)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if res.Added != 0 || res.Updated != 0 || res.Obsolete != 0 || len(res.Items) != 2 {
		t.Fatalf("Refresh без изменений: +%d ~%d -%d, строк %d", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}

	// ── Расчёт изменился: новая группа m3 и другое количество у m1.
	idF := f.addBoq("m3", true, 4, 7, "RUB", "в цене", 0, "основн.", "")
	f.exec(`UPDATE public.boq_items SET quantity = 20 WHERE tender_id = $1::uuid AND material_name_id = $2::uuid AND quantity = 10`,
		f.tenderID, f.mat["m1"])
	res, err = svc.Refresh(ctx, f.tenderID)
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
	if g1b.Quantity == nil || *g1b.Quantity != 20 {
		t.Fatalf("количество m1 после Refresh: %v", g1b.Quantity)
	}
	edited, _ := bsmFindByID(t, res.Items, gUSD.ID)
	if edited.Name != "Бетон правленый" || edited.PricePerUnit != 1000.13 || edited.QuoteLink == nil {
		t.Fatalf("правки пользователя потеряны: %+v", edited)
	}
	if res2, err := svc.Refresh(ctx, f.tenderID); err != nil || res2.Added != 0 || res2.Updated != 0 || res2.Obsolete != 0 {
		t.Fatalf("повторный Refresh: %+v, %v", res2, err)
	}

	// ── Строка расчёта исчезла → obsolete, строка остаётся с нулями.
	f.exec(`DELETE FROM public.boq_items WHERE id = $1::uuid`, idF)
	res, err = svc.Refresh(ctx, f.tenderID)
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
	if res, err = svc.Refresh(ctx, f.tenderID); err != nil || res.Obsolete != 0 {
		t.Fatalf("повторный Refresh после obsolete: %+v, %v", res, err)
	}

	// ── Расчёт опустел совсем (пустой набор ключей) → выпавшими станут все живые с количеством.
	f.exec(`DELETE FROM public.boq_items WHERE tender_id = $1::uuid`, f.tenderID)
	res, err = svc.Refresh(ctx, f.tenderID)
	if err != nil {
		t.Fatalf("Refresh 4: %v", err)
	}
	if res.Obsolete != 2 || res.Added != 0 || len(res.Items) != 3 {
		t.Fatalf("Refresh при пустом расчёте: +%d ~%d -%d, строк %d, want obsolete 2", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}
}

// Ранее посеянные вспомогательные строки не отдаются и не входят в счётчики Refresh;
// ручные строки видны; вспомогательные материалы расчёта не сеются.
func TestTenderBsmIntegration_AuxHidden(t *testing.T) {
	f := newBsmFixture(t)
	ctx := context.Background()
	svc := NewTenderBsmService(repository.NewTenderBsmRepo(f.pool))

	// Таблица уже не пуста: посев не запускается, есть «старая» вспомогательная строка и ручная.
	f.exec(`INSERT INTO public.tender_bsm_items
	          (tender_id, seed_key, material_name_id, material_type, name, unit_code, quantity, price_per_unit, usage_count)
	        VALUES ($1::uuid, 'legacy-aux', $2::uuid, 'вспомогат.', 'Старая вспомогательная', 'шт', 3, 10, 1)`,
		f.tenderID, f.mat["m1"])
	manual, err := svc.Create(ctx, f.tenderID, TenderBsmCreateInput{Name: "Ручная", UnitCode: "шт", PricePerUnit: 5})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	f.addBoq("m2", true, 4, 20, "RUB", "в цене", 0, "вспомогат.", "")

	items, err := svc.List(ctx, f.tenderID)
	if err != nil || len(items) != 1 || items[0].ID != manual.ID {
		t.Fatalf("List: %+v, err=%v, want только ручную строку", items, err)
	}
	res, err := svc.Refresh(ctx, f.tenderID)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if res.Added != 0 || res.Updated != 0 || res.Obsolete != 0 || len(res.Items) != 1 || res.Items[0].ID != manual.ID {
		t.Fatalf("Refresh: +%d ~%d -%d, строк %d, want 0/0/0 и только ручная", res.Added, res.Updated, res.Obsolete, len(res.Items))
	}
	var q float64
	if err := f.pool.QueryRow(ctx, `SELECT quantity::float8 FROM public.tender_bsm_items
	                                WHERE tender_id = $1::uuid AND seed_key = 'legacy-aux'`, f.tenderID).Scan(&q); err != nil || q != 3 {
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

	// Литеральное правило ТЗ: посев — только если у тендера нет НИ ОДНОЙ строки,
	// поэтому ручная строка до первого List отключает посев.
	f.addBoq("m1", true, 1, 100, "RUB", "в цене", 0, "основн.", "")
	items, err := svc.List(ctx, f.tenderID)
	if err != nil || len(items) != 2 {
		t.Fatalf("List после ручных строк: %d, %v (посев не должен срабатывать)", len(items), err)
	}
	// Refresh при этом добирает группы расчёта.
	res, err := svc.Refresh(ctx, f.tenderID)
	if err != nil || res.Added != 1 || len(res.Items) != 3 {
		t.Fatalf("Refresh: %+v, %v", res, err)
	}
	// Ручные строки не считаются «выпавшими из расчёта».
	if res.Obsolete != 0 {
		t.Fatalf("ручные строки обнулены: obsolete=%d", res.Obsolete)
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
	if _, err := svc.Refresh(ctx, noSuchTender); !errors.Is(err, repository.ErrTenderBsmTenderNotFound) {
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
