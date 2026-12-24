package services

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/calc"
	"github.com/su10/hubtender/backend/internal/repository"
)

func bsmF(v float64) *float64 { return &v }
func bsmS(v string) *string   { return &v }

const (
	bsmMat1 = "11111111-1111-1111-1111-111111111111"
	bsmMat2 = "22222222-2222-2222-2222-222222222222"
	bsmDcc1 = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
)

// bsmRow — RUB-материал «в цене» с количеством qty и ценой rate.
func bsmRow(qty, rate float64) repository.TenderBsmSourceRow {
	return repository.TenderBsmSourceRow{
		MaterialNameID:       bsmS(bsmMat1),
		DetailCostCategoryID: bsmS(bsmDcc1),
		Unit:                 "м3",
		Name:                 "Бетон",
		Quantity:             bsmF(qty),
		UnitRate:             bsmF(rate),
		CurrencyType:         bsmS("RUB"),
		DeliveryPriceType:    bsmS("в цене"),
	}
}

func bsmOnlyGroup(t *testing.T, rows []repository.TenderBsmSourceRow, rates calc.CurrencyRates) repository.TenderBsmSeedGroup {
	t.Helper()
	got := BuildTenderBsmSeed(rows, rates)
	if len(got) != 1 {
		t.Fatalf("групп = %d, want 1: %+v", len(got), got)
	}
	return got[0]
}

func TestTenderBsmSeed_RubDeliveryInPrice(t *testing.T) {
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{bsmRow(10, 100)}, calc.CurrencyRates{})
	if g.PricePerUnit != 100 || g.Quantity != 10 || g.UsageCount != 1 {
		t.Fatalf("price/qty/usage = %v/%v/%v", g.PricePerUnit, g.Quantity, g.UsageCount)
	}
	if want := bsmMat1 + "|" + bsmDcc1 + "|м3|10000"; g.SeedKey != want {
		t.Fatalf("seed_key = %q, want %q", g.SeedKey, want)
	}
	if g.Name != "Бетон" || g.UnitCode != "м3" {
		t.Fatalf("name/unit = %q/%q", g.Name, g.UnitCode)
	}
}

func TestTenderBsmSeed_DeliveryNotInPrice3Percent(t *testing.T) {
	r := bsmRow(1, 100)
	r.DeliveryPriceType = bsmS("не в цене")
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
	if g.PricePerUnit != 103 {
		t.Fatalf("price = %v, want 103", g.PricePerUnit)
	}
}

func TestTenderBsmSeed_DeliveryAmount(t *testing.T) {
	r := bsmRow(1, 100)
	r.DeliveryPriceType = bsmS("суммой")
	r.DeliveryAmount = bsmF(12.5)
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
	if g.PricePerUnit != 112.5 {
		t.Fatalf("price = %v, want 112.5", g.PricePerUnit)
	}
}

func TestTenderBsmSeed_UsdWithRate(t *testing.T) {
	r := bsmRow(2, 10)
	r.CurrencyType = bsmS("USD")
	r.DeliveryPriceType = bsmS("не в цене")
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{USDRate: bsmF(90)})
	// 10×90 + 10×90×3% = 927
	if g.PricePerUnit != 927 {
		t.Fatalf("price = %v, want 927", g.PricePerUnit)
	}
}

func TestTenderBsmSeed_MissingRateFallsBackToTotalPerQty(t *testing.T) {
	r := bsmRow(4, 10)
	r.CurrencyType = bsmS("EUR")
	r.TotalAmount = bsmF(480) // 4 × 120 руб.
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
	if g.PricePerUnit != 120 {
		t.Fatalf("price = %v, want 120", g.PricePerUnit)
	}
}

func TestTenderBsmSeed_MissingRateFallbackUsesEffectiveQty(t *testing.T) {
	r := bsmRow(4, 10)
	r.CurrencyType = bsmS("CNY")
	r.ConsumptionCoefficient = bsmF(2)
	r.TotalAmount = bsmF(480) // эфф. кол-во 8 → 60
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{CNYRate: bsmF(0)})
	if g.PricePerUnit != 60 || g.Quantity != 8 {
		t.Fatalf("price/qty = %v/%v, want 60/8", g.PricePerUnit, g.Quantity)
	}
}

func TestTenderBsmSeed_MissingRateZeroQtyGivesZeroPrice(t *testing.T) {
	r := bsmRow(0, 10)
	r.CurrencyType = bsmS("USD")
	r.TotalAmount = bsmF(480)
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
	if g.PricePerUnit != 0 {
		t.Fatalf("price = %v, want 0", g.PricePerUnit)
	}
}

func TestTenderBsmSeed_ConsumptionCoefficient(t *testing.T) {
	cases := []struct {
		name      string
		coef      *float64
		hasParent bool
		wantQty   float64
	}{
		{"коэффициент применяется", bsmF(1.5), false, 15},
		{"с родителем — 1", bsmF(1.5), true, 10},
		{"nil — 1", nil, false, 10},
		{"0 — 1", bsmF(0), false, 10},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := bsmRow(10, 100)
			r.ConsumptionCoefficient = c.coef
			r.HasParent = c.hasParent
			g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
			if g.Quantity != c.wantQty {
				t.Fatalf("quantity = %v, want %v", g.Quantity, c.wantQty)
			}
		})
	}
}

func TestTenderBsmSeed_PriceRoundedToKopecks(t *testing.T) {
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{bsmRow(1, 10.006)}, calc.CurrencyRates{})
	if g.PricePerUnit != 10.01 {
		t.Fatalf("price = %v, want 10.01", g.PricePerUnit)
	}
	if !strings.HasSuffix(g.SeedKey, "|1001") {
		t.Fatalf("seed_key = %q, want suffix |1001", g.SeedKey)
	}
}

func TestTenderBsmSeed_GroupsSumQuantityAndCountUsage(t *testing.T) {
	a, b := bsmRow(10, 100), bsmRow(5, 100)
	b.ConsumptionCoefficient = bsmF(2)
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{a, b}, calc.CurrencyRates{})
	if g.Quantity != 20 || g.UsageCount != 2 {
		t.Fatalf("qty/usage = %v/%v, want 20/2", g.Quantity, g.UsageCount)
	}
}

func TestTenderBsmSeed_DifferentPriceUnitOrCostSplitGroups(t *testing.T) {
	base := bsmRow(1, 100)
	otherPrice := bsmRow(1, 101)
	otherUnit := bsmRow(1, 100)
	otherUnit.Unit = "т"
	otherCost := bsmRow(1, 100)
	otherCost.DetailCostCategoryID = nil
	otherMat := bsmRow(1, 100)
	otherMat.MaterialNameID = bsmS(bsmMat2)

	got := BuildTenderBsmSeed([]repository.TenderBsmSourceRow{base, otherPrice, otherUnit, otherCost, otherMat}, calc.CurrencyRates{})
	if len(got) != 5 {
		t.Fatalf("групп = %d, want 5", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].SeedKey >= got[i].SeedKey {
			t.Fatalf("не отсортировано по seed_key: %q >= %q", got[i-1].SeedKey, got[i].SeedKey)
		}
	}
	var noCost *repository.TenderBsmSeedGroup
	for i := range got {
		if got[i].DetailCostCategoryID == nil {
			noCost = &got[i]
		}
	}
	if noCost == nil || noCost.SeedKey != bsmMat1+"||м3|10000" {
		t.Fatalf("ключ без затраты: %+v", noCost)
	}
}

func TestTenderBsmSeed_DeterministicAcrossRepeatedRuns(t *testing.T) {
	rows := []repository.TenderBsmSourceRow{bsmRow(0.1, 5), bsmRow(0.2, 5), bsmRow(0.3, 5), bsmRow(7, 6)}
	first := BuildTenderBsmSeed(rows, calc.CurrencyRates{})
	second := BuildTenderBsmSeed(rows, calc.CurrencyRates{})
	if len(first) != len(second) {
		t.Fatalf("разная длина")
	}
	for i := range first {
		if first[i].SeedKey != second[i].SeedKey || first[i].Quantity != second[i].Quantity {
			t.Fatalf("недетерминированно: %+v vs %+v", first[i], second[i])
		}
	}
	// 0.1+0.2+0.3 в float64 даёт шум; количество должно быть чистым.
	for _, g := range first {
		if g.PricePerUnit == 5 && g.Quantity != 0.6 {
			t.Fatalf("quantity = %v, want 0.6", g.Quantity)
		}
	}
}

func TestTenderBsmSeed_MaterialType(t *testing.T) {
	mk := func(types ...*string) []repository.TenderBsmSourceRow {
		var rows []repository.TenderBsmSourceRow
		for _, mt := range types {
			r := bsmRow(1, 100)
			r.MaterialType = mt
			rows = append(rows, r)
		}
		return rows
	}
	main, aux := bsmS("основн."), bsmS("вспомогат.")
	cases := []struct {
		name string
		rows []repository.TenderBsmSourceRow
		want string // "" — NULL
	}{
		{"есть основной", mk(aux, main, nil), "основн."},
		{"основной и вспомогательные", mk(aux, main, aux), "основн."},
		{"типа нет", mk(nil, nil), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := bsmOnlyGroup(t, c.rows, calc.CurrencyRates{})
			switch {
			case c.want == "" && g.MaterialType != nil:
				t.Fatalf("material_type = %q, want NULL", *g.MaterialType)
			case c.want != "" && (g.MaterialType == nil || *g.MaterialType != c.want):
				t.Fatalf("material_type = %v, want %q", g.MaterialType, c.want)
			}
		})
	}
}

func TestTenderBsmSeed_QuoteLinkMode(t *testing.T) {
	mk := func(links ...*string) []repository.TenderBsmSourceRow {
		var rows []repository.TenderBsmSourceRow
		for _, l := range links {
			r := bsmRow(1, 100)
			r.QuoteLink = l
			rows = append(rows, r)
		}
		return rows
	}
	cases := []struct {
		name string
		rows []repository.TenderBsmSourceRow
		want string // "" — NULL
	}{
		{"самая частая", mk(bsmS("b"), bsmS("a"), bsmS("b"), nil), "b"},
		{"ничья — лексикографически меньшая", mk(bsmS("z"), bsmS("a"), bsmS("z"), bsmS("a")), "a"},
		{"пустые игнорируются", mk(bsmS(""), nil), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := bsmOnlyGroup(t, c.rows, calc.CurrencyRates{})
			switch {
			case c.want == "" && g.QuoteLink != nil:
				t.Fatalf("quote_link = %q, want NULL", *g.QuoteLink)
			case c.want != "" && (g.QuoteLink == nil || *g.QuoteLink != c.want):
				t.Fatalf("quote_link = %v, want %q", g.QuoteLink, c.want)
			}
		})
	}
}

func TestTenderBsmSeed_EmptyNameAndEmpty(t *testing.T) {
	r := bsmRow(1, 100)
	r.Name = "   "
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{r}, calc.CurrencyRates{})
	if g.Name != "(без наименования)" {
		t.Fatalf("name = %q", g.Name)
	}
	if got := BuildTenderBsmSeed(nil, calc.CurrencyRates{}); len(got) != 0 {
		t.Fatalf("пустой вход → %d групп", len(got))
	}
}

// ─── Валидация ───────────────────────────────────────────────────────────

func bsmIsValidationErr(err error) bool {
	var v *TenderBsmValidationError
	return errors.As(err, &v)
}

func TestTenderBsmValidate_NameAndUnit(t *testing.T) {
	if v, err := ValidateTenderBsmName("  Бетон В25  "); err != nil || v != "Бетон В25" {
		t.Fatalf("name = %q, %v", v, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("я", 1001)} {
		if _, err := ValidateTenderBsmName(bad); !bsmIsValidationErr(err) {
			t.Fatalf("name %q: err = %v", bad, err)
		}
	}
	if _, err := ValidateTenderBsmName(strings.Repeat("я", 1000)); err != nil {
		t.Fatalf("1000 рун должно проходить: %v", err)
	}
	if v, err := ValidateTenderBsmUnit(" м3 "); err != nil || v != "м3" {
		t.Fatalf("unit = %q, %v", v, err)
	}
	for _, bad := range []string{"", "  ", strings.Repeat("м", 51)} {
		if _, err := ValidateTenderBsmUnit(bad); !bsmIsValidationErr(err) {
			t.Fatalf("unit %q: err = %v", bad, err)
		}
	}
}

func TestTenderBsmValidate_Price(t *testing.T) {
	inf := math.Inf(1)
	nan := math.NaN()
	if v, err := ValidateTenderBsmPrice(10.456); err != nil || v != 10.46 {
		t.Fatalf("price = %v, %v", v, err)
	}
	if v, err := ValidateTenderBsmPrice(0); err != nil || v != 0 {
		t.Fatalf("0: %v, %v", v, err)
	}
	if _, err := ValidateTenderBsmPrice(1e12); err != nil {
		t.Fatalf("1e12 должно проходить: %v", err)
	}
	for _, bad := range []float64{-0.01, 1e12 + 1e6, inf, -inf, nan} {
		if _, err := ValidateTenderBsmPrice(bad); !bsmIsValidationErr(err) {
			t.Fatalf("price %v: err = %v", bad, err)
		}
	}
}

func TestTenderBsmValidate_QuoteLinkAndCost(t *testing.T) {
	if v, err := NormalizeTenderBsmQuoteLink("   "); err != nil || v != nil {
		t.Fatalf("пустая ссылка → nil: %v, %v", v, err)
	}
	if v, err := NormalizeTenderBsmQuoteLink(" https://x.test/a "); err != nil || v == nil || *v != "https://x.test/a" {
		t.Fatalf("ссылка: %v, %v", v, err)
	}
	if _, err := NormalizeTenderBsmQuoteLink(strings.Repeat("a", 2001)); !bsmIsValidationErr(err) {
		t.Fatalf("длинная ссылка: %v", err)
	}
	if v, err := NormalizeTenderBsmCostID(""); err != nil || v != nil {
		t.Fatalf("пустая затрата → nil: %v, %v", v, err)
	}
	if v, err := NormalizeTenderBsmCostID(bsmDcc1); err != nil || v == nil || *v != bsmDcc1 {
		t.Fatalf("затрата: %v, %v", v, err)
	}
	if _, err := NormalizeTenderBsmCostID("not-a-uuid"); !bsmIsValidationErr(err) {
		t.Fatalf("плохой uuid: %v", err)
	}
}

func TestTenderBsmValidate_IDs(t *testing.T) {
	if _, err := ValidateTenderBsmIDs(nil); !bsmIsValidationErr(err) {
		t.Fatalf("пусто: %v", err)
	}
	if _, err := ValidateTenderBsmIDs([]string{bsmMat1, "x"}); !bsmIsValidationErr(err) {
		t.Fatalf("плохой id: %v", err)
	}
	if got, err := ValidateTenderBsmIDs([]string{bsmMat1, bsmMat2}); err != nil || len(got) != 2 {
		t.Fatalf("валидные: %v, %v", got, err)
	}
	many := make([]string, 2001)
	for i := range many {
		many[i] = bsmMat1
	}
	if _, err := ValidateTenderBsmIDs(many); !bsmIsValidationErr(err) {
		t.Fatalf("2001 id: %v", err)
	}
	if _, err := ValidateTenderBsmIDs(many[:2000]); err != nil {
		t.Fatalf("2000 id должно проходить: %v", err)
	}
}

func TestTenderBsmValidate_CreateAndUpdate(t *testing.T) {
	c, err := ValidateTenderBsmCreate(TenderBsmCreateInput{
		Name: " Арматура ", UnitCode: " т ", PricePerUnit: 1.234, QuoteLink: "", DetailCostCategoryID: "",
	})
	if err != nil || c.Name != "Арматура" || c.UnitCode != "т" || c.PricePerUnit != 1.23 ||
		c.QuoteLink != nil || c.DetailCostCategoryID != nil {
		t.Fatalf("create = %+v, %v", c, err)
	}
	if _, err := ValidateTenderBsmCreate(TenderBsmCreateInput{Name: "x", UnitCode: "", PricePerUnit: 1}); !bsmIsValidationErr(err) {
		t.Fatalf("create без единицы: %v", err)
	}
	if _, err := ValidateTenderBsmCreate(TenderBsmCreateInput{Name: "x", UnitCode: "т", DetailCostCategoryID: "zzz"}); !bsmIsValidationErr(err) {
		t.Fatalf("create с плохой затратой: %v", err)
	}

	if _, err := ValidateTenderBsmUpdate(TenderBsmUpdateInput{}); !bsmIsValidationErr(err) {
		t.Fatalf("update без полей: %v", err)
	}
	u, err := ValidateTenderBsmUpdate(TenderBsmUpdateInput{QuoteLink: bsmS("  ")})
	if err != nil || !u.SetQuoteLink || u.QuoteLink != nil || u.Name != nil {
		t.Fatalf("очистка ссылки: %+v, %v", u, err)
	}
	u, err = ValidateTenderBsmUpdate(TenderBsmUpdateInput{Name: bsmS(" Н "), PricePerUnit: bsmF(2.5)})
	if err != nil || u.Name == nil || *u.Name != "Н" || u.PricePerUnit == nil || *u.PricePerUnit != 2.5 || u.SetQuoteLink {
		t.Fatalf("update = %+v, %v", u, err)
	}
	if _, err := ValidateTenderBsmUpdate(TenderBsmUpdateInput{Name: bsmS(" ")}); !bsmIsValidationErr(err) {
		t.Fatalf("update с пустым именем: %v", err)
	}
}

func TestTenderBsmSeed_MixedGroupCountsOnlyMain(t *testing.T) {
	main, aux := bsmRow(10, 100), bsmRow(5, 100)
	main.MaterialType, aux.MaterialType = bsmS("основн."), bsmS("вспомогат.")
	noType := bsmRow(2, 100)
	g := bsmOnlyGroup(t, []repository.TenderBsmSourceRow{aux, main, noType}, calc.CurrencyRates{})
	if g.Quantity != 12 || g.UsageCount != 2 {
		t.Fatalf("qty/usage = %v/%v, want 12/2 (вспомогательная строка не считается)", g.Quantity, g.UsageCount)
	}
	if g.MaterialType == nil || *g.MaterialType != "основн." {
		t.Fatalf("material_type = %v, want основн.", g.MaterialType)
	}
}

func TestTenderBsmSeed_OnlyAuxGivesNoGroup(t *testing.T) {
	a, b := bsmRow(1, 100), bsmRow(2, 200)
	a.MaterialType, b.MaterialType = bsmS("вспомогат."), bsmS("вспомогат.")
	if got := BuildTenderBsmSeed([]repository.TenderBsmSourceRow{a, b}, calc.CurrencyRates{}); len(got) != 0 {
		t.Fatalf("групп = %d, want 0: %+v", len(got), got)
	}
}

func TestTenderBsmValidate_UpdateKPFileID(t *testing.T) {
	const id = "0f0f0f0f-0f0f-0f0f-0f0f-0f0f0f0f0f0f"
	cases := []struct {
		name    string
		body    string
		wantErr bool // ошибка проверки (400)
		set     bool
		value   string // "" — NULL
	}{
		{"нет поля, других полей нет", `{}`, true, false, ""},
		{"нет поля, есть имя — привязку не трогаем", `{"name":"a"}`, false, false, ""},
		{"null снимает привязку", `{"kp_file_id":null}`, false, true, ""},
		{"uuid", `{"kp_file_id":"` + id + `"}`, false, true, id},
		{"uuid с пробелами", `{"kp_file_id":" ` + id + ` "}`, false, true, id},
		{"мусор", `{"kp_file_id":"zzz"}`, true, false, ""},
		{"пустая строка", `{"kp_file_id":""}`, true, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var in TenderBsmUpdateInput
			if err := json.Unmarshal([]byte(c.body), &in); err != nil {
				t.Fatalf("разбор JSON: %v", err)
			}
			u, err := ValidateTenderBsmUpdate(in)
			if c.wantErr {
				if !bsmIsValidationErr(err) {
					t.Fatalf("ожидалась ошибка проверки, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if u.SetKPFileID != c.set {
				t.Fatalf("SetKPFileID = %v, want %v", u.SetKPFileID, c.set)
			}
			switch {
			case c.value == "" && u.KPFileID != nil:
				t.Fatalf("KPFileID = %q, want NULL", *u.KPFileID)
			case c.value != "" && (u.KPFileID == nil || *u.KPFileID != c.value):
				t.Fatalf("KPFileID = %v, want %q", u.KPFileID, c.value)
			}
		})
	}
	// Не строка и не null — ошибка разбора тела (handler ответит 400).
	for _, body := range []string{`{"kp_file_id":5}`, `{"kp_file_id":true}`, `{"kp_file_id":{}}`} {
		var in TenderBsmUpdateInput
		if err := json.Unmarshal([]byte(body), &in); err == nil {
			t.Errorf("%s: ожидалась ошибка разбора", body)
		}
	}
}

func TestTenderBsmValidate_UpdateDetailCostCategoryID(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool // ошибка проверки (400)
		set     bool
		value   string // "" — NULL
	}{
		{"нет поля, других полей нет", `{}`, true, false, ""},
		{"нет поля, есть имя — затрату не трогаем", `{"name":"a"}`, false, false, ""},
		{"только null снимает затрату", `{"detail_cost_category_id":null}`, false, true, ""},
		{"пустая строка снимает затрату", `{"detail_cost_category_id":""}`, false, true, ""},
		{"только uuid", `{"detail_cost_category_id":"` + bsmDcc1 + `"}`, false, true, bsmDcc1},
		{"uuid с пробелами", `{"detail_cost_category_id":" ` + bsmDcc1 + ` "}`, false, true, bsmDcc1},
		{"мусор", `{"detail_cost_category_id":"zzz"}`, true, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var in TenderBsmUpdateInput
			if err := json.Unmarshal([]byte(c.body), &in); err != nil {
				t.Fatalf("разбор JSON: %v", err)
			}
			u, err := ValidateTenderBsmUpdate(in)
			if c.wantErr {
				if !bsmIsValidationErr(err) {
					t.Fatalf("ожидалась ошибка проверки, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if u.SetDetailCostCategoryID != c.set {
				t.Fatalf("SetDetailCostCategoryID = %v, want %v", u.SetDetailCostCategoryID, c.set)
			}
			switch {
			case c.value == "" && u.DetailCostCategoryID != nil:
				t.Fatalf("DetailCostCategoryID = %q, want NULL", *u.DetailCostCategoryID)
			case c.value != "" && (u.DetailCostCategoryID == nil || *u.DetailCostCategoryID != c.value):
				t.Fatalf("DetailCostCategoryID = %v, want %q", u.DetailCostCategoryID, c.value)
			}
		})
	}
}
