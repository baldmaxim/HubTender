package services

import (
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

// bsmGrp — новая группа расчёта: количество qty, цена price.
func bsmDupGrp(key, name string, qty, price float64) repository.TenderBsmSeedGroup {
	return repository.TenderBsmSeedGroup{SeedKey: key, Name: name, UnitCode: "м3", Quantity: qty, PricePerUnit: price, UsageCount: 1}
}

func bsmDupVis(name string, price float64) repository.TenderBsmVisibleRow {
	return repository.TenderBsmVisibleRow{ID: "id-" + name, Name: name, UnitCode: "шт", PricePerUnit: price}
}

func bsmDupKeys(groups []repository.TenderBsmSeedGroup) []string {
	out := make([]string, len(groups))
	for i, g := range groups {
		out[i] = g.SeedKey
	}
	return out
}

func bsmDupEqKeys(got []repository.TenderBsmSeedGroup, want ...string) bool {
	k := bsmDupKeys(got)
	if len(k) != len(want) {
		return false
	}
	for i := range k {
		if k[i] != want[i] {
			return false
		}
	}
	return true
}

// Дубль внутри одного обновления: две затраты, одно имя и цена — остаётся группа с большей суммой.
func TestPlanTenderBsmRefreshGroups_DuplicateInsideRefresh(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmDupGrp("a", "Бетон B25", 12000, 100), // 1,2 млн
		bsmDupGrp("b", "Бетон B25", 20000, 100), // 2 млн — победитель
	}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, nil)
	if !bsmDupEqKeys(got, "b") || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [b], 1", bsmDupKeys(got), dups)
	}
	if got[0].Quantity != 20000 {
		t.Fatalf("количества не должны сливаться: %v", got[0].Quantity)
	}
}

// При равенстве сумм остаётся меньший seed_key, независимо от порядка входа.
func TestPlanTenderBsmRefreshGroups_TieSmallerSeedKey(t *testing.T) {
	for _, in := range [][]repository.TenderBsmSeedGroup{
		{bsmDupGrp("b", "Бетон", 20000, 100), bsmDupGrp("a", "Бетон", 20000, 100)},
		{bsmDupGrp("a", "Бетон", 20000, 100), bsmDupGrp("b", "Бетон", 20000, 100)},
	} {
		got, dups, _ := PlanTenderBsmRefreshGroups(in, nil, nil)
		if !bsmDupEqKeys(got, "a") || dups != 1 {
			t.Fatalf("got %v, дублей %d, want [a], 1", bsmDupKeys(got), dups)
		}
	}
}

func TestPlanTenderBsmRefreshGroups_AgainstManualRow(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{bsmDupGrp("a", "Бетон B25", 20000, 100)}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("Бетон B25", 100)})
	if len(got) != 0 || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [], 1", bsmDupKeys(got), dups)
	}
}

// Видимая строка другой затраты (посеянная) тоже блокирует: затрата в ключ не входит.
func TestPlanTenderBsmRefreshGroups_AgainstSeededRowOfOtherCost(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{bsmDupGrp("a", "Арматура А500", 30000, 70)}
	visible := []repository.TenderBsmVisibleRow{{ID: "x", Name: "Арматура А500", UnitCode: "т", PricePerUnit: 70}}
	existing := map[string]struct{}{"other": {}}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, existing, visible)
	if len(got) != 0 || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [], 1", bsmDupKeys(got), dups)
	}
}

// Пара 0,8 млн + 1,5 млн: меньшая отбрасывается порогом (не дубль) и не выбивает большую.
func TestPlanTenderBsmRefreshGroups_ThresholdBeforeDedup(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmDupGrp("big", "Кабель", 15000, 100),
		bsmDupGrp("small", "Кабель", 8000, 100),
	}
	for _, in := range [][]repository.TenderBsmSeedGroup{groups, {groups[1], groups[0]}} {
		got, dups, _ := PlanTenderBsmRefreshGroups(in, nil, nil)
		if !bsmDupEqKeys(got, "big") || dups != 0 {
			t.Fatalf("got %v, дублей %d, want [big], 0", bsmDupKeys(got), dups)
		}
	}
	// Если большая заблокирована видимой строкой, малая всё равно ниже порога и не считается дублем.
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("Кабель", 100)})
	if len(got) != 0 || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [], 1", bsmDupKeys(got), dups)
	}
}

// Регистр, пробелы и знаки в имени не мешают; цена сравнивается в копейках.
func TestPlanTenderBsmRefreshGroups_NameNormalizationAndPrice(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{bsmDupGrp("a", "  БЕТОН   b25, F150 ", 20000, 100)}
	if got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("бетон B25 f150", 100.0)}); len(got) != 0 || dups != 1 {
		t.Fatalf("регистр/пробелы: %v, дублей %d", bsmDupKeys(got), dups)
	}
	// Шум float до копеек не мешает.
	if got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("Бетон B25 F150", 100.004)}); len(got) != 0 || dups != 1 {
		t.Fatalf("копейки: %v, дублей %d", bsmDupKeys(got), dups)
	}
	// Другая цена — не дубль.
	if got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("Бетон B25 F150", 100.01)}); !bsmDupEqKeys(got, "a") || dups != 0 {
		t.Fatalf("разная цена: %v, дублей %d", bsmDupKeys(got), dups)
	}
	// Две новые группы с разной ценой — обе остаются.
	two := []repository.TenderBsmSeedGroup{bsmDupGrp("a", "Бетон", 20000, 100), bsmDupGrp("b", "Бетон", 20000, 110)}
	if got, dups, _ := PlanTenderBsmRefreshGroups(two, nil, nil); !bsmDupEqKeys(got, "a", "b") || dups != 0 {
		t.Fatalf("две цены: %v, дублей %d", bsmDupKeys(got), dups)
	}
}

// Существующий seed_key проходит, даже если совпадает с видимой строкой (в том числе со своей же).
func TestPlanTenderBsmRefreshGroups_ExistingKeyPasses(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmDupGrp("old", "Бетон", 5, 100), // ниже порога, но ключ уже в таблице
		bsmDupGrp("new", "Бетон", 20000, 100),
	}
	existing := map[string]struct{}{"old": {}}
	visible := []repository.TenderBsmVisibleRow{bsmDupVis("Бетон", 100)}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, existing, visible)
	if !bsmDupEqKeys(got, "old") || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [old], 1", bsmDupKeys(got), dups)
	}
}

// Пустое нормализованное имя дублем не считается; порядок входа сохраняется.
func TestPlanTenderBsmRefreshGroups_EmptyNameAndOrder(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmDupGrp("z", "", 20000, 100),
		bsmDupGrp("y", " -- ", 20000, 100),
		bsmDupGrp("x", "Бетон", 20000, 100),
	}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, []repository.TenderBsmVisibleRow{bsmDupVis("", 100)})
	if !bsmDupEqKeys(got, "z", "y", "x") || dups != 0 {
		t.Fatalf("got %v, дублей %d", bsmDupKeys(got), dups)
	}
}

// Оставшаяся новая группа без ссылки получает ссылку отброшенного дубля; вход не меняется.
func TestPlanTenderBsmRefreshGroups_InsertTakesDuplicateLink(t *testing.T) {
	spaces := "  "
	big := bsmDupGrp("big", "Бетон", 20000, 100)
	big.QuoteLink = &spaces
	groups := []repository.TenderBsmSeedGroup{big, bsmLinkGrp("small", "Бетон", 12000, 100, "https://small")}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, nil, nil)
	if !bsmDupEqKeys(got, "big") || dups != 1 {
		t.Fatalf("got %v, дублей %d, want [big], 1", bsmDupKeys(got), dups)
	}
	if derefStr(got[0].QuoteLink) != "https://small" {
		t.Fatalf("ссылка %q, want https://small", derefStr(got[0].QuoteLink))
	}
	if groups[0].QuoteLink != &spaces || spaces != "  " {
		t.Fatalf("входной срез изменён")
	}
}

// Своя ссылка оставшейся группы не заменяется.
func TestPlanTenderBsmRefreshGroups_InsertKeepsOwnLink(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmLinkGrp("big", "Бетон", 20000, 100, "https://own"),
		bsmLinkGrp("small", "Бетон", 12000, 100, "https://small"),
	}
	got, _, _ := PlanTenderBsmRefreshGroups(groups, nil, nil)
	if !bsmDupEqKeys(got, "big") || derefStr(got[0].QuoteLink) != "https://own" {
		t.Fatalf("got %v", bsmDupKeys(got))
	}
}

// Подходит и ссылка группы ниже порога; группа с существующим seed_key не меняется.
func TestPlanTenderBsmRefreshGroups_InsertTakesBelowThresholdLink(t *testing.T) {
	groups := []repository.TenderBsmSeedGroup{
		bsmDupGrp("big", "Бетон", 20000, 100),
		bsmLinkGrp("low", "Бетон", 1, 100, "https://low"),
		bsmDupGrp("old", "Бетон", 5, 100),
	}
	got, dups, _ := PlanTenderBsmRefreshGroups(groups, map[string]struct{}{"old": {}}, nil)
	if !bsmDupEqKeys(got, "big", "old") || dups != 0 {
		t.Fatalf("got %v, дублей %d, want [big old], 0", bsmDupKeys(got), dups)
	}
	if derefStr(got[0].QuoteLink) != "https://low" || got[1].QuoteLink != nil {
		t.Fatalf("ссылки %q, %q", derefStr(got[0].QuoteLink), derefStr(got[1].QuoteLink))
	}
}

// ─── Дозаполнение ссылок на КП ────────────────────────────────────────────

func bsmLinkGrp(key, name string, qty, price float64, link string) repository.TenderBsmSeedGroup {
	g := bsmDupGrp(key, name, qty, price)
	if link != "" {
		g.QuoteLink = &link
	}
	return g
}

func bsmFills(groups []repository.TenderBsmSeedGroup, visible ...repository.TenderBsmVisibleRow) map[string]string {
	_, _, fills := PlanTenderBsmRefreshGroups(groups, nil, visible)
	out := map[string]string{}
	for _, f := range fills {
		out[f.ID] = f.QuoteLink
	}
	return out
}

func TestPlanTenderBsmRefreshGroups_LinkFills(t *testing.T) {
	row := func(name, seedKey, link string) repository.TenderBsmVisibleRow {
		v := bsmDupVis(name, 100)
		v.ID = "1"
		if seedKey != "" {
			v.SeedKey = &seedKey
		}
		if link != "" {
			v.QuoteLink = &link
		}
		return v
	}
	withLink := []repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 20000, 100, "https://kp")}
	cases := []struct {
		name    string
		groups  []repository.TenderBsmSeedGroup
		visible repository.TenderBsmVisibleRow
		want    string
	}{
		{"дубль с пустой ссылкой", withLink, row("бетон.", "", ""), "https://kp"},
		{"ссылка из пробелов — пустая", withLink, row("Бетон", "", "  "), "https://kp"},
		{"дубль с непустой ссылкой", withLink, row("Бетон", "", "https://own"), ""},
		{"группа ниже порога", []repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 1, 100, "https://low")},
			row("Бетон", "", ""), "https://low"},
		{"имя изменено, по seed_key", withLink, row("Переименовано", "a", ""), "https://kp"},
		{"seed_key важнее наименования",
			[]repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Иное", 1, 1, "https://seed"), bsmLinkGrp("b", "Бетон", 20000, 100, "https://dup")},
			row("Бетон", "a", ""), "https://seed"},
		{"две группы с одним ключом — с большей суммой",
			[]repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 1, 100, "https://small"), bsmLinkGrp("b", "Бетон", 2, 100, "https://big")},
			row("Бетон", "", ""), "https://big"},
		{"лучшая без ссылки не мешает",
			[]repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 20000, 100, ""), bsmLinkGrp("b", "Бетон", 1, 100, "https://kp2")},
			row("Бетон", "a", ""), "https://kp2"},
		{"группа без ссылки", []repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 20000, 100, "")}, row("Бетон", "a", ""), ""},
		{"другая цена", []repository.TenderBsmSeedGroup{bsmLinkGrp("a", "Бетон", 20000, 101, "https://kp")}, row("Бетон", "", ""), ""},
		{"пустое имя по наименованию не сопоставляется", []repository.TenderBsmSeedGroup{bsmLinkGrp("a", "", 20000, 100, "https://kp")},
			row("", "", ""), ""},
	}
	for _, c := range cases {
		if got := bsmFills(c.groups, c.visible)["1"]; got != c.want {
			t.Errorf("%s: ссылка %q, want %q", c.name, got, c.want)
		}
	}
}
