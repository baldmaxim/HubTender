package services

import (
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestTenderBsmNormalizeName(t *testing.T) {
	if a, b := NormalizeBsmName("Бетон B25, F150."), NormalizeBsmName("бетон  в25 f150"); a != b || a == "" {
		t.Fatalf("«Бетон B25, F150.» = %q, «бетон  в25 f150» = %q", a, b)
	}
	cases := []struct{ in, want string }{
		{"Щебень Ёлочка", "щебеньелочка"},
		{"Ёж", "еж"},
		{"Лист 2×3", "лист2х3"},
		{"Лист 2х3", "лист2х3"}, // кириллическая «х»
		{"Лист 2x3", "лист2х3"}, // латинская x
		{"ABEKMHOPCTYX", "авекмнорстух"},
		{"  --- !!! ", ""},
		{"Труба Ø57 (ст.20)", "трубаø57ст20"},
	}
	for _, c := range cases {
		if got := NormalizeBsmName(c.in); got != c.want {
			t.Errorf("NormalizeBsmName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTenderBsmValidateRefreshScope(t *testing.T) {
	const a, b = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	if _, err := ValidateTenderBsmRefreshScope(TenderBsmRefreshInput{}); !bsmIsValidationErr(err) ||
		err.Error() != "Выберите затрату: категорию или детализацию" {
		t.Fatalf("пустая область: %v", err)
	}
	if _, err := ValidateTenderBsmRefreshScope(TenderBsmRefreshInput{CostCategoryID: "  "}); !bsmIsValidationErr(err) {
		t.Fatalf("пробелы вместо id: %v", err)
	}
	for _, in := range []TenderBsmRefreshInput{
		{CostCategoryID: "zzz"}, {DetailCostCategoryID: "zzz"}, {CostCategoryID: a, DetailCostCategoryID: "zzz"},
	} {
		if _, err := ValidateTenderBsmRefreshScope(in); !bsmIsValidationErr(err) {
			t.Fatalf("неверный UUID %+v: %v", in, err)
		}
	}
	if s, err := ValidateTenderBsmRefreshScope(TenderBsmRefreshInput{CostCategoryID: a}); err != nil ||
		s.CostCategoryID == nil || *s.CostCategoryID != a || s.DetailCostCategoryID != nil {
		t.Fatalf("категория: %+v, %v", s, err)
	}
	if s, err := ValidateTenderBsmRefreshScope(TenderBsmRefreshInput{DetailCostCategoryID: b}); err != nil ||
		s.DetailCostCategoryID == nil || *s.DetailCostCategoryID != b || s.CostCategoryID != nil {
		t.Fatalf("детализация: %+v, %v", s, err)
	}
	// Оба — главнее детализация.
	if s, err := ValidateTenderBsmRefreshScope(TenderBsmRefreshInput{CostCategoryID: a, DetailCostCategoryID: b}); err != nil ||
		s.DetailCostCategoryID == nil || *s.DetailCostCategoryID != b || s.CostCategoryID != nil {
		t.Fatalf("оба: %+v, %v", s, err)
	}
}

// Порог: строго больше 1 000 000; ровно миллион — не добавляется.
func TestTenderBsmMinGroupSum(t *testing.T) {
	cases := []struct {
		qty, price float64
		want       bool
	}{
		{10000, 100, false},      // ровно 1 000 000
		{10000, 100.01, true},    // 1 000 100
		{999999.99, 1, false},    // чуть ниже
		{1000000.01, 1, true},    // на копейку выше
		{3, 333333.33, false},    // 999 999,99
		{3, 333333.34, true},     // 1 000 000,02
		{0.3, 3333333.4, true},   // 0.3 × 3 333 333,4 = 1 000 000,02 (шум float не мешает)
		{0.3, 3333333.33, false}, // 999 999,999 → до копеек 1 000 000,00
	}
	for _, c := range cases {
		if got := repository.TenderBsmGroupAboveMinSum(c.qty, c.price); got != c.want {
			t.Errorf("above(%v × %v) = %v, want %v", c.qty, c.price, got, c.want)
		}
	}
	if repository.TenderBsmMinGroupSum != 1_000_000 {
		t.Fatalf("порог = %v", repository.TenderBsmMinGroupSum)
	}
}

func bsmImpRow(name, unit string, price float64, link string) TenderBsmImportRowInput {
	return TenderBsmImportRowInput{Name: name, UnitCode: unit, PricePerUnit: price, QuoteLink: link}
}

func TestTenderBsmValidateImport(t *testing.T) {
	ok := TenderBsmImportInput{Rows: []TenderBsmImportRowInput{
		bsmImpRow("  Бетон  ", " м3 ", 100.456, " https://x "),
		bsmImpRow("Кабель", "", 0, ""),
	}}
	rows, cost, err := ValidateTenderBsmImport(ok)
	if err != nil || cost != nil || len(rows) != 2 {
		t.Fatalf("ok: %+v %v %v", rows, cost, err)
	}
	if rows[0].Name != "Бетон" || rows[0].UnitCode != "м3" || rows[0].PricePerUnit != 100.46 ||
		rows[0].QuoteLink == nil || *rows[0].QuoteLink != "https://x" {
		t.Fatalf("нормализация: %+v", rows[0])
	}
	if rows[1].UnitCode != "" || rows[1].QuoteLink != nil {
		t.Fatalf("пустые единица/ссылка: %+v", rows[1])
	}

	const dcc = "11111111-1111-1111-1111-111111111111"
	if _, c, err := ValidateTenderBsmImport(TenderBsmImportInput{Rows: ok.Rows, DetailCostCategoryID: dcc}); err != nil || c == nil || *c != dcc {
		t.Fatalf("затрата: %v %v", c, err)
	}
	if _, _, err := ValidateTenderBsmImport(TenderBsmImportInput{Rows: ok.Rows, DetailCostCategoryID: "zzz"}); !bsmIsValidationErr(err) {
		t.Fatalf("плохой UUID затраты: %v", err)
	}

	if _, _, err := ValidateTenderBsmImport(TenderBsmImportInput{}); !bsmIsValidationErr(err) {
		t.Fatalf("0 строк: %v", err)
	}
	many := make([]TenderBsmImportRowInput, 5001)
	for i := range many {
		many[i] = bsmImpRow("a", "шт", 1, "")
	}
	if _, _, err := ValidateTenderBsmImport(TenderBsmImportInput{Rows: many}); !bsmIsValidationErr(err) {
		t.Fatalf("5001 строка: %v", err)
	}
	if _, _, err := ValidateTenderBsmImport(TenderBsmImportInput{Rows: many[:5000]}); err != nil {
		t.Fatalf("5000 строк: %v", err)
	}

	bad := []struct {
		name string
		row  TenderBsmImportRowInput
		want string
	}{
		{"пустое имя", bsmImpRow("  ", "шт", 1, ""), "Строка 2:"},
		{"длинное имя", bsmImpRow(strings.Repeat("я", 1001), "шт", 1, ""), "Строка 2:"},
		{"отрицательная цена", bsmImpRow("a", "шт", -1, ""), "Строка 2:"},
		{"цена > 1e12", bsmImpRow("a", "шт", 1e12+1, ""), "Строка 2:"},
		{"длинная единица", bsmImpRow("a", strings.Repeat("м", 51), 1, ""), "Строка 2:"},
		{"длинная ссылка", bsmImpRow("a", "шт", 1, strings.Repeat("h", 2001)), "Строка 2:"},
	}
	for _, c := range bad {
		in := TenderBsmImportInput{Rows: []TenderBsmImportRowInput{bsmImpRow("ok", "шт", 1, ""), c.row}}
		_, _, err := ValidateTenderBsmImport(in)
		if !bsmIsValidationErr(err) || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// Граничные значения допустимы.
	edge := TenderBsmImportInput{Rows: []TenderBsmImportRowInput{
		bsmImpRow(strings.Repeat("я", 1000), strings.Repeat("м", 50), 1e12, strings.Repeat("h", 2000)),
	}}
	if _, _, err := ValidateTenderBsmImport(edge); err != nil {
		t.Fatalf("границы: %v", err)
	}
}

func bsmVis(id, name, unit string, price float64, link string) repository.TenderBsmVisibleRow {
	v := repository.TenderBsmVisibleRow{ID: id, Name: name, UnitCode: unit, PricePerUnit: price}
	if link != "" {
		v.QuoteLink = &link
	}
	return v
}

func bsmFileRow(name, unit string, price float64, link string) repository.TenderBsmImportRow {
	r := repository.TenderBsmImportRow{Name: name, UnitCode: unit, PricePerUnit: price}
	if link != "" {
		r.QuoteLink = &link
	}
	return r
}

func TestTenderBsmPlanImport_UpdateByNormalizedName(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{bsmVis("1", "Бетон B25, F150.", "м3", 100, "https://old")}
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("бетон  в25 f150", "м³", 120.5, "https://new")})
	if plan.Updated != 1 || plan.Added != 0 || plan.Unchanged != 0 || len(plan.Updates) != 1 || len(plan.Inserts) != 0 {
		t.Fatalf("plan: %+v", plan)
	}
	u := plan.Updates[0]
	if u.ID != "1" || u.PricePerUnit == nil || *u.PricePerUnit != 120.5 ||
		u.UnitCode == nil || *u.UnitCode != "м³" || u.QuoteLink == nil || *u.QuoteLink != "https://new" {
		t.Fatalf("update: %+v", u)
	}
}

func TestTenderBsmPlanImport_PartialChange(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{bsmVis("1", "Кабель", "м", 10, "")}
	// Изменилась только ссылка (у существующей её не было).
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("кабель", "м", 10, "https://q")})
	if plan.Updated != 1 || plan.Updates[0].PricePerUnit != nil || plan.Updates[0].UnitCode != nil || plan.Updates[0].QuoteLink == nil {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestTenderBsmPlanImport_Unchanged(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{bsmVis("1", "Кабель", "м", 10.004, "https://q")}
	// Цена в копейках та же (10.00 == 10.004 → 1000), единица/ссылка те же.
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("КАБЕЛЬ", "м", 10, "https://q")})
	if plan.Unchanged != 1 || plan.Updated != 0 || len(plan.Updates) != 0 {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestTenderBsmPlanImport_EmptyUnitAndLinkDoNotWipe(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{bsmVis("1", "Кабель", "м", 10, "https://q")}
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("Кабель", "", 10, "")})
	if plan.Unchanged != 1 || plan.Updated != 0 {
		t.Fatalf("пустые единица/ссылка не должны затирать: %+v", plan)
	}
	// Цена 0 из файла — это изменение цены (цена всегда есть).
	plan = PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("Кабель", "", 0, "")})
	if plan.Updated != 1 || plan.Updates[0].PricePerUnit == nil || *plan.Updates[0].PricePerUnit != 0 ||
		plan.Updates[0].UnitCode != nil || plan.Updates[0].QuoteLink != nil {
		t.Fatalf("цена 0: %+v", plan)
	}
}

func TestTenderBsmPlanImport_EveryMatchingRow(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{
		bsmVis("1", "Кабель", "м", 10, ""),
		bsmVis("2", "кабель.", "м", 20, ""),
		bsmVis("3", "Кабель", "м", 30, ""),
	}
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{bsmFileRow("КАБЕЛЬ", "м", 20, "")})
	if plan.Updated != 2 || plan.Unchanged != 1 || len(plan.Updates) != 2 {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestTenderBsmPlanImport_NewRowAndSkipped(t *testing.T) {
	plan := PlanTenderBsmImport(nil, []repository.TenderBsmImportRow{
		bsmFileRow("Новая", "шт", 5, "https://n"),
		bsmFileRow("Без единицы", "", 5, ""),
		bsmFileRow("  ...  ", "шт", 5, ""), // пустой ключ
	})
	if plan.Added != 1 || plan.Skipped != 2 || len(plan.Inserts) != 1 || plan.Inserts[0].Name != "Новая" {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestTenderBsmPlanImport_FileDuplicates(t *testing.T) {
	existing := []repository.TenderBsmVisibleRow{bsmVis("1", "Кабель", "м", 10, "")}
	plan := PlanTenderBsmImport(existing, []repository.TenderBsmImportRow{
		bsmFileRow("Новая", "шт", 5, ""),
		bsmFileRow("новая.", "кг", 7, ""),       // дубль новой
		bsmFileRow("Кабель", "м", 11, ""),       // обновление
		bsmFileRow("КАБЕЛЬ", "м", 99, ""),       // дубль: учтена первая
		bsmFileRow("Без ед. дубль", "", 1, ""),  // skipped
		bsmFileRow("без ед дубль", "шт", 1, ""), // дубль, а не вставка
	})
	if plan.Added != 1 || plan.Updated != 1 || plan.Duplicates != 3 || plan.Skipped != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	if plan.Inserts[0].UnitCode != "шт" || plan.Inserts[0].PricePerUnit != 5 {
		t.Fatalf("побеждает первая строка: %+v", plan.Inserts[0])
	}
	if p := plan.Updates[0].PricePerUnit; p == nil || *p != 11 {
		t.Fatalf("побеждает первая строка: %+v", plan.Updates[0])
	}
}
