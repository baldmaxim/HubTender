package services

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Сопоставление со строками БСМ по нормализованному наименованию: отбор групп
// «Обновить из расчёта» и импорт из Excel (с учётом затраты из файла).

const (
	tenderBsmImportMinRows = 1
	tenderBsmImportMaxRows = 5000
	// tenderBsmImportMaxRowCosts — сколько затрат-кандидатов принимается на строку.
	tenderBsmImportMaxRowCosts = 20
)

// bsmLookalikes — латинские двойники кириллицы (после приведения к нижнему регистру)
// и знак умножения, который в наименованиях пишут вместо «х».
var bsmLookalikes = map[rune]rune{
	'ё': 'е',
	'a': 'а', 'b': 'в', 'c': 'с', 'e': 'е', 'h': 'н', 'k': 'к',
	'm': 'м', 'o': 'о', 'p': 'р', 't': 'т', 'x': 'х', 'y': 'у',
	'×': 'х',
}

// NormalizeBsmName — ключ сопоставления наименований: нижний регистр, ё→е,
// латинские двойники → кириллица, затем остаются только буквы и цифры (пробелы,
// точки, запятые и прочие знаки отбрасываются). Пустой результат — строка не
// сопоставляется.
func NormalizeBsmName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if m, ok := bsmLookalikes[r]; ok {
			r = m
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bsmDupKey — ключ дубля: нормализованное наименование и цена в копейках.
// Единица и затрата в ключ не входят. Пустое имя — ключа нет (ok=false).
func bsmDupKey(name string, price float64) (string, bool) {
	n := NormalizeBsmName(name)
	if n == "" {
		return "", false
	}
	return n + "|" + strconv.FormatInt(bsmCents(price), 10), true
}

// PlanTenderBsmRefreshGroups — чистый отбор групп «Обновить из расчёта».
//
// Группы с seed_key, уже имеющимся в таблице (existingKeys, в том числе удалённые
// строки), проходят без изменений. Остальные (новые) сперва фильтруются порогом
// TenderBsmGroupAboveMinSum (ниже порога — отбрасываются молча), затем дедуплицируются:
// группа отбрасывается (duplicates++), если её ключ (наименование + цена в копейках)
// совпал с любой видимой строкой тендера. Среди новых групп с одним ключом остаётся
// одна — с большей суммой (количество × цена), при равенстве — с меньшим seed_key;
// количества не сливаются. Оставшаяся новая группа без ссылки получает ссылку лучшей
// группы со ссылкой с тем же ключом (копия, входной срез не меняется). Порядок
// результата — порядок входа. Третье значение — ссылки на КП для видимых строк без
// ссылки (bsmLinkFills), по ВСЕМ группам.
func PlanTenderBsmRefreshGroups(groups []repository.TenderBsmSeedGroup, existingKeys map[string]struct{}, visible []repository.TenderBsmVisibleRow) ([]repository.TenderBsmSeedGroup, int, []repository.TenderBsmLinkFill) {
	taken := make(map[string]struct{}, len(visible))
	for _, v := range visible {
		if k, ok := bsmDupKey(v.Name, v.PricePerUnit); ok {
			taken[k] = struct{}{}
		}
	}

	// best — индекс победителя среди новых групп с данным ключом.
	best := map[string]int{}
	candidates := make([]int, 0, len(groups)) // новые группы выше порога, с ключом
	keep := make([]bool, len(groups))
	for i, g := range groups {
		if _, exists := existingKeys[g.SeedKey]; exists {
			keep[i] = true
			continue
		}
		if !repository.TenderBsmGroupAboveMinSum(g.Quantity, g.PricePerUnit) {
			continue
		}
		k, ok := bsmDupKey(g.Name, g.PricePerUnit)
		if !ok {
			keep[i] = true // пустое наименование дублем не считается
			continue
		}
		candidates = append(candidates, i)
		if j, seen := best[k]; !seen || bsmGroupBetter(g, groups[j]) {
			best[k] = i
		}
	}

	duplicates := 0
	for _, i := range candidates {
		g := groups[i]
		k, _ := bsmDupKey(g.Name, g.PricePerUnit)
		if _, dup := taken[k]; dup || best[k] != i {
			duplicates++
			continue
		}
		keep[i] = true
	}

	bySeed, byDup := bsmGroupLinks(groups)
	out := make([]repository.TenderBsmSeedGroup, 0, len(groups))
	for i, g := range groups {
		if !keep[i] {
			continue
		}
		// g — копия: ссылка отброшенного дубля не теряется, вход не меняется.
		if _, exists := existingKeys[g.SeedKey]; !exists && !bsmHasLink(g.QuoteLink) {
			if k, ok := bsmDupKey(g.Name, g.PricePerUnit); ok {
				if donor, found := byDup[k]; found {
					link := *donor.QuoteLink
					g.QuoteLink = &link
				}
			}
		}
		out = append(out, g)
	}
	return out, duplicates, bsmLinkFills(bySeed, byDup, visible)
}

// bsmGroupLinks — ссылки всех групп расчёта: по seed_key и по ключу дубля (лучшая по
// bsmGroupBetter группа СО ССЫЛКОЙ). Порог и отсев дублей здесь не действуют.
func bsmGroupLinks(groups []repository.TenderBsmSeedGroup) (map[string]string, map[string]repository.TenderBsmSeedGroup) {
	bySeed := map[string]string{}
	byDup := map[string]repository.TenderBsmSeedGroup{}
	for _, g := range groups {
		if !bsmHasLink(g.QuoteLink) {
			continue
		}
		bySeed[g.SeedKey] = *g.QuoteLink
		if k, ok := bsmDupKey(g.Name, g.PricePerUnit); ok {
			if cur, seen := byDup[k]; !seen || bsmGroupBetter(g, cur) {
				byDup[k] = g
			}
		}
	}
	return bySeed, byDup
}

// bsmLinkFills — для видимых строк с пустой ссылкой: ссылка группы с их seed_key,
// иначе лучшей группы со ссылкой с тем же наименованием и ценой (bsmGroupLinks).
func bsmLinkFills(bySeed map[string]string, byDup map[string]repository.TenderBsmSeedGroup, visible []repository.TenderBsmVisibleRow) []repository.TenderBsmLinkFill {
	var out []repository.TenderBsmLinkFill
	for _, v := range visible {
		if bsmHasLink(v.QuoteLink) {
			continue
		}
		link := bySeed[derefStr(v.SeedKey)]
		if link == "" {
			if k, ok := bsmDupKey(v.Name, v.PricePerUnit); ok {
				link = derefStr(byDup[k].QuoteLink)
			}
		}
		if link != "" {
			out = append(out, repository.TenderBsmLinkFill{ID: v.ID, QuoteLink: link})
		}
	}
	return out
}

// bsmHasLink — ссылка есть и состоит не из одних пробелов.
func bsmHasLink(link *string) bool { return strings.TrimSpace(derefStr(link)) != "" }

// bsmGroupBetter — a предпочтительнее b: больше сумма, при равенстве меньший seed_key.
func bsmGroupBetter(a, b repository.TenderBsmSeedGroup) bool {
	sa, sb := bsmCents(a.Quantity*a.PricePerUnit), bsmCents(b.Quantity*b.PricePerUnit)
	if sa != sb {
		return sa > sb
	}
	return a.SeedKey < b.SeedKey
}

// TenderBsmImportRowInput — строка тела POST …/bsm/import.
type TenderBsmImportRowInput struct {
	Name         string  `json:"name"`
	UnitCode     string  `json:"unit_code"`
	PricePerUnit float64 `json:"price_per_unit"`
	QuoteLink    string  `json:"quote_link"`
	// DetailCostCategoryIDs — затрата из файла: подходящие детализации в порядке
	// предпочтения (без локации в файле — все локации). Пусто — затраты в файле нет.
	DetailCostCategoryIDs []string `json:"detail_cost_category_ids"`
}

// TenderBsmImportInput — тело POST …/bsm/import.
type TenderBsmImportInput struct {
	Rows []TenderBsmImportRowInput `json:"rows"`
	// DetailCostCategoryID — затрата по умолчанию для НОВЫХ строк без своей затраты.
	DetailCostCategoryID string `json:"detail_cost_category_id"`
}

// ValidateTenderBsmImport проверяет файл: 1…5000 строк; единица и ссылка могут
// быть пустыми. Ошибки — с номером строки (по порядку в теле, с 1).
func ValidateTenderBsmImport(in TenderBsmImportInput) ([]repository.TenderBsmImportRow, *string, error) {
	n := len(in.Rows)
	if n < tenderBsmImportMinRows {
		return nil, nil, bsmInvalid("В файле нет строк для импорта")
	}
	if n > tenderBsmImportMaxRows {
		return nil, nil, bsmInvalid("Слишком много строк за раз (максимум %d)", tenderBsmImportMaxRows)
	}
	costID, err := NormalizeTenderBsmCostID(in.DetailCostCategoryID)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]repository.TenderBsmImportRow, n)
	for i, r := range in.Rows {
		fail := func(err error) error {
			return bsmInvalid("Строка %d: %s", i+1, err.Error())
		}
		name, err := ValidateTenderBsmName(r.Name)
		if err != nil {
			return nil, nil, fail(err)
		}
		price, err := ValidateTenderBsmPrice(r.PricePerUnit)
		if err != nil {
			return nil, nil, fail(err)
		}
		unit := strings.TrimSpace(r.UnitCode)
		if utf8.RuneCountInString(unit) > tenderBsmUnitMaxRunes {
			return nil, nil, fail(bsmInvalid("Единица измерения длиннее %d символов", tenderBsmUnitMaxRunes))
		}
		link, err := NormalizeTenderBsmQuoteLink(r.QuoteLink)
		if err != nil {
			return nil, nil, fail(err)
		}
		costs, err := normalizeBsmRowCosts(r.DetailCostCategoryIDs)
		if err != nil {
			return nil, nil, fail(err)
		}
		rows[i] = repository.TenderBsmImportRow{Name: name, UnitCode: unit, PricePerUnit: price, QuoteLink: link, CostIDs: costs}
	}
	return rows, costID, nil
}

func bsmCents(v float64) int64 { return int64(math.Round(v * 100)) }

// normalizeBsmRowCosts — затраты строки файла: trim, нижний регистр, без пустых и
// повторов, каждая — UUID, не больше tenderBsmImportMaxRowCosts.
func normalizeBsmRowCosts(ids []string) ([]string, error) {
	var out []string
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		if !IsTenderBsmUUID(id) {
			return nil, bsmInvalid("Некорректный идентификатор затраты")
		}
		if len(out) == tenderBsmImportMaxRowCosts {
			return nil, bsmInvalid("Слишком много затрат у строки (максимум %d)", tenderBsmImportMaxRowCosts)
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

// PlanTenderBsmImport — чистый планировщик импорта: видимые строки БСМ + строки
// файла → UPDATE/INSERT и счётчики.
//
// Файл дедуплицируется по паре (нормализованное имя, первая затрата): первая
// строка побеждает, остальные — duplicates; строка без затраты при наличии в файле
// того же имени с затратой — тоже duplicates. Пустой ключ имени — skipped.
//
// Имя без затраты в файле: строка достаётся всем строкам БСМ с этим именем. Имя с
// затратой: строки БСМ распределяются между строками файла (assignBsmByCost),
// каждая — не более чем одной. У доставшихся цена (в копейках), непустые единица и
// ссылка, а также затрата, если её надо поставить, обновляются при отличии
// (updated), иначе unchanged; наименование и seed_key не меняются. Строке файла,
// которой ничего не досталось: без единицы — skipped, иначе новая ручная (added).
func PlanTenderBsmImport(existing []repository.TenderBsmVisibleRow, rows []repository.TenderBsmImportRow) repository.TenderBsmImportPlan {
	var plan repository.TenderBsmImportPlan
	byKey := make(map[string][]int, len(existing))
	for i, e := range existing {
		if k := NormalizeBsmName(e.Name); k != "" {
			byKey[k] = append(byKey[k], i)
		}
	}

	insert := make([]bool, len(rows))
	for _, group := range groupBsmFileRows(rows, &plan) {
		matches := byKey[group.key]
		var takes []bsmTake
		if len(rows[group.rows[0]].CostIDs) == 0 {
			// Без затраты в группе ровно одна строка файла.
			for _, i := range matches {
				takes = append(takes, bsmTake{row: group.rows[0], existing: i})
			}
		} else {
			takes = assignBsmByCost(existing, matches, rows, group.rows)
		}
		taken := make(map[int]bool, len(group.rows))
		for _, t := range takes {
			taken[t.row] = true
			applyBsmTake(&plan, existing[t.existing], rows[t.row], t.setCost)
		}
		for _, r := range group.rows {
			insert[r] = !taken[r]
		}
	}

	// Вставки — в порядке файла.
	for i, row := range rows {
		if !insert[i] {
			continue
		}
		if row.UnitCode == "" {
			plan.Skipped++
			continue
		}
		plan.Inserts = append(plan.Inserts, row)
		plan.Added++
	}
	return plan
}

// bsmFileGroup — строки файла (индексы, после дедупликации) с одним ключом имени.
type bsmFileGroup struct {
	key  string
	rows []int
}

// groupBsmFileRows отсеивает пустые имена и дубли файла и группирует остаток по
// имени в порядке первого появления.
func groupBsmFileRows(rows []repository.TenderBsmImportRow, plan *repository.TenderBsmImportPlan) []bsmFileGroup {
	keys := make([]string, len(rows))
	withCost := map[string]bool{}
	for i, row := range rows {
		keys[i] = NormalizeBsmName(row.Name)
		if len(row.CostIDs) > 0 {
			withCost[keys[i]] = true
		}
	}

	var groups []bsmFileGroup
	index := map[string]int{}
	seen := map[[2]string]bool{}
	for i, row := range rows {
		key := keys[i]
		if key == "" {
			plan.Skipped++
			continue
		}
		pair := [2]string{key}
		if len(row.CostIDs) > 0 {
			pair[1] = row.CostIDs[0]
		}
		if (pair[1] == "" && withCost[key]) || seen[pair] {
			plan.Duplicates++
			continue
		}
		seen[pair] = true
		g, ok := index[key]
		if !ok {
			g = len(groups)
			index[key] = g
			groups = append(groups, bsmFileGroup{key: key})
		}
		groups[g].rows = append(groups[g].rows, i)
	}
	return groups
}

// bsmTake — строка БСМ existing достаётся строке файла row; setCost — поставить
// ей первую затрату строки файла.
type bsmTake struct {
	row, existing int
	setCost       bool
}

// assignBsmByCost распределяет строки БСМ с одним именем (matches) между строками
// файла с затратой (fileRows). Сначала обслуживаются строки файла с одной затратой,
// затем с несколькими.
func assignBsmByCost(existing []repository.TenderBsmVisibleRow, matches []int, rows []repository.TenderBsmImportRow, fileRows []int) []bsmTake {
	order := make([]int, 0, len(fileRows))
	for _, single := range []bool{true, false} {
		for _, r := range fileRows {
			if (len(rows[r].CostIDs) == 1) == single {
				order = append(order, r)
			}
		}
	}

	var takes []bsmTake
	used := map[int]bool{} // индексы строк БСМ
	got := map[int]bool{}  // индексы строк файла
	take := func(r, i int, setCost bool) {
		used[i], got[r] = true, true
		takes = append(takes, bsmTake{row: r, existing: i, setCost: setCost})
	}

	// 1. Строки с затратой из списка строки файла: затрата не меняется.
	for _, r := range order {
		costs := make(map[string]bool, len(rows[r].CostIDs))
		for _, id := range rows[r].CostIDs {
			costs[id] = true
		}
		for _, i := range matches {
			if !used[i] && costs[derefStr(existing[i].DetailCostCategoryID)] {
				take(r, i, false)
			}
		}
	}
	// 2. Строки без затраты: единственной строке файла — все, иначе по одной тем,
	// кому ещё ничего не досталось.
	var bare []int
	for _, i := range matches {
		if !used[i] && existing[i].DetailCostCategoryID == nil {
			bare = append(bare, i)
		}
	}
	if len(order) == 1 {
		for _, i := range bare {
			take(order[0], i, true)
		}
	} else {
		for _, r := range order {
			if !got[r] && len(bare) > 0 {
				take(r, bare[0], true)
				bare = bare[1:]
			}
		}
	}
	// 3. Единственная строка БСМ переносится в затрату единственной строки файла.
	if len(order) == 1 && !got[order[0]] && len(matches) == 1 {
		take(order[0], matches[0], true)
	}
	return takes
}

// applyBsmTake сравнивает строку БСМ со строкой файла и добавляет правку или
// учитывает строку как не изменившуюся.
func applyBsmTake(plan *repository.TenderBsmImportPlan, e repository.TenderBsmVisibleRow, row repository.TenderBsmImportRow, setCost bool) {
	upd := repository.TenderBsmImportUpdate{ID: e.ID}
	changed := false
	if bsmCents(e.PricePerUnit) != bsmCents(row.PricePerUnit) {
		p := row.PricePerUnit
		upd.PricePerUnit, changed = &p, true
	}
	if row.UnitCode != "" && row.UnitCode != e.UnitCode {
		u := row.UnitCode
		upd.UnitCode, changed = &u, true
	}
	if row.QuoteLink != nil && *row.QuoteLink != "" && (e.QuoteLink == nil || *e.QuoteLink != *row.QuoteLink) {
		l := *row.QuoteLink
		upd.QuoteLink, changed = &l, true
	}
	if setCost && derefStr(e.DetailCostCategoryID) != row.CostIDs[0] {
		c := row.CostIDs[0]
		upd.DetailCostCategoryID, changed = &c, true
	}
	if !changed {
		plan.Unchanged++
		return
	}
	plan.Updates = append(plan.Updates, upd)
	plan.Updated++
}

// Import импортирует строки из Excel: совпавшие по наименованию обновляются,
// новые (с единицей измерения) добавляются ручными строками.
func (s *TenderBsmService) Import(ctx context.Context, tenderID string, in TenderBsmImportInput) (*repository.TenderBsmImportResult, error) {
	rows, costID, err := ValidateTenderBsmImport(in)
	if err != nil {
		return nil, err
	}
	res, err := s.repo.Import(ctx, tenderID, costID, rows, PlanTenderBsmImport)
	if err != nil {
		return nil, fmt.Errorf("tenderBsmService.Import: %w", err)
	}
	return res, nil
}
