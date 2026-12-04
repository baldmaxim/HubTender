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

// Импорт БСМ из Excel: сопоставление строк файла со строками БСМ по
// нормализованному наименованию.

const (
	tenderBsmImportMinRows = 1
	tenderBsmImportMaxRows = 5000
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
// количества не сливаются. Порядок результата — порядок входа.
func PlanTenderBsmRefreshGroups(groups []repository.TenderBsmSeedGroup, existingKeys map[string]struct{}, visible []repository.TenderBsmVisibleRow) ([]repository.TenderBsmSeedGroup, int) {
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

	out := make([]repository.TenderBsmSeedGroup, 0, len(groups))
	for i, g := range groups {
		if keep[i] {
			out = append(out, g)
		}
	}
	return out, duplicates
}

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
}

// TenderBsmImportInput — тело POST …/bsm/import.
type TenderBsmImportInput struct {
	Rows                 []TenderBsmImportRowInput `json:"rows"`
	DetailCostCategoryID string                    `json:"detail_cost_category_id"`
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
		rows[i] = repository.TenderBsmImportRow{Name: name, UnitCode: unit, PricePerUnit: price, QuoteLink: link}
	}
	return rows, costID, nil
}

func bsmCents(v float64) int64 { return int64(math.Round(v * 100)) }

// PlanTenderBsmImport — чистый планировщик импорта: видимые строки БСМ + строки
// файла → UPDATE/INSERT и счётчики.
//
// Файл дедуплицируется по нормализованному имени (первая строка побеждает,
// остальные — duplicates). Строка файла с пустым ключом — skipped. Для КАЖДОЙ
// строки БСМ с тем же ключом: цена (в копейках), непустая единица и непустая
// ссылка, если отличаются, обновляются (updated), иначе unchanged; наименование
// существующей строки не меняется. Нет совпадений: без единицы — skipped, иначе
// новая ручная строка (added).
func PlanTenderBsmImport(existing []repository.TenderBsmVisibleRow, rows []repository.TenderBsmImportRow) repository.TenderBsmImportPlan {
	var plan repository.TenderBsmImportPlan
	byKey := make(map[string][]int, len(existing))
	for i, e := range existing {
		if k := NormalizeBsmName(e.Name); k != "" {
			byKey[k] = append(byKey[k], i)
		}
	}

	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		key := NormalizeBsmName(row.Name)
		if key == "" {
			plan.Skipped++
			continue
		}
		if _, dup := seen[key]; dup {
			plan.Duplicates++
			continue
		}
		seen[key] = struct{}{}

		matches := byKey[key]
		if len(matches) == 0 {
			if row.UnitCode == "" {
				plan.Skipped++
				continue
			}
			plan.Inserts = append(plan.Inserts, row)
			plan.Added++
			continue
		}
		for _, i := range matches {
			e := existing[i]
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
			if changed {
				plan.Updates = append(plan.Updates, upd)
				plan.Updated++
			} else {
				plan.Unchanged++
			}
		}
	}
	return plan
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
