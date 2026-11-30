package qaxlsx

import (
	"fmt"
	"strings"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// Раздел уточнений из листа «Несоответствия СТУ/ТУ» (§8).
const stuSectionName = "Несоответствия СТУ/ТУ"

// execStatusFromText — статус исполнения по тексту ячейки (§8). «Не…» проверяется раньше «выполн/учтен».
func execStatusFromText(s string) string {
	n := qamatch.Normalize(s)
	switch {
	case strings.Contains(n, "не треб"):
		return ExecNotNeeded
	case strings.Contains(n, "в работе"):
		return ExecInProgress
	case strings.Contains(n, "не выполн"), strings.Contains(n, "не учтен"):
		return ExecOpen
	case strings.Contains(n, "выполн"), strings.Contains(n, "учтен"):
		return ExecDone
	}
	return ExecOpen
}

// parseClarSheet разбирает листы уточнений (tz_edit, СТУ/ТУ, calc_check).
func (w *Workbook) parseClarSheet(name string, sd *sheetData, lay legacyLayout, sh *LegacySheet, res *LegacyResult) {
	var recs []*LegacyClarification
	var dis []Disputed
	for i := sd.headerEndRow(lay.headerRow); i < len(sd.rows); i++ {
		row := sd.rows[i]
		rowNo := i + 1
		if rowIsEmpty(row) || isNumberingRow(row) {
			continue
		}
		get := func(role string) string { return CleanText(cellAt(row, lay.col(role))) }
		number := normalizeNumber(cellAt(row, lay.col(lcNumber)))

		c := &LegacyClarification{Sheet: name, Row: rowNo, Number: number, Responsible: get(lcResponsible), Section: name}
		switch lay.kind {
		case SheetTZEdit:
			c.Kind = KindTZEdit
			c.Appendix, c.OriginalText, c.ProposedText = get(lcAppendix), get(lcOriginal), get(lcProposed)
			c.Rationale, c.PricingNote, c.Legend = get(lcRationale), get(lcPricing), get(lcLegend)
		case SheetSTU:
			c.Kind = KindTZEdit
			c.Section = stuSectionName
			c.Appendix = get(lcSection) // колонка «Раздел» — в «приложение/пункт»: отдельного поля у неё нет
			c.OriginalText, c.Rationale, c.Note = get(lcOriginal), get(lcRationale), get(lcNote)
		case SheetCalcCheck:
			c.Kind = KindCalcCheck
			c.RequiredText, c.DocumentRef = get(lcRequired), get(lcRationale)
			c.ExecStatus = execStatusFromText(get(lcStatus))
		}

		if !c.hasContent() {
			if number != "" {
				sh.SkippedTemplateRows++ // «пустая шаблонная строка» — заполнен только №
			} else {
				dis = append(dis, Disputed{name, rowNo, "Нет данных в распознанных колонках"})
			}
			continue
		}
		if number == "" {
			c.NeedsReview = reviewNoNumber
		}
		recs = append(recs, c)
	}

	used := map[string]bool{}
	for _, c := range recs {
		c.Key = fmt.Sprintf("%s|%s", name, c.Number)
		if c.Number == "" || used[c.Key] {
			if c.Number != "" {
				c.NeedsReview = joinReview(c.NeedsReview, fmt.Sprintf("Повтор номера %s на листе", c.Number))
			}
			c.Key = fmt.Sprintf("%s|%s", name, textKeyPart(c.mainText()))
		}
		if used[c.Key] {
			dis = append(dis, Disputed{name, c.Row, "Дубль записи без номера — запись не перенесена"})
			continue
		}
		used[c.Key] = true
		c.Hash = hashFields(c.Kind, c.Section, c.Appendix, c.OriginalText, c.ProposedText, c.Rationale, c.RequiredText,
			c.DocumentRef, c.Responsible, c.ExecStatus, c.Note, c.PricingNote, c.Legend)
		if c.NeedsReview != "" {
			dis = append(dis, Disputed{name, c.Row, c.NeedsReview})
		}
		sh.Clarifications++
		res.Clarifications = append(res.Clarifications, *c)
	}
	res.Disputed = append(res.Disputed, dis...)
}

// hasContent — заполнено хоть одно содержательное поле (не только №).
func (c *LegacyClarification) hasContent() bool {
	for _, s := range []string{c.Appendix, c.OriginalText, c.ProposedText, c.Rationale, c.RequiredText,
		c.DocumentRef, c.Responsible, c.Note, c.PricingNote, c.Legend} {
		if strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

// mainText — текст для ключа записи без номера.
func (c *LegacyClarification) mainText() string {
	for _, s := range []string{c.OriginalText, c.RequiredText, c.ProposedText, c.Rationale, c.Appendix, c.Note} {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
