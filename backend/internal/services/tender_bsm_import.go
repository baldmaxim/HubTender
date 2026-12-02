package services

import (
	"context"
	"fmt"
	"math"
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
