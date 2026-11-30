package qaxlsx

import (
	"fmt"
	"strings"
)

// AnswerRow — строка ответного файла. Locator — «Лист!R12», RowNo — номер строки (1-based).
type AnswerRow struct {
	Locator      string
	RowNo        int
	FormNo       *int
	ExternalID   string
	QuestionText string
	Ref          string
	Answer       string
	Raw          []string
	Images       []RowImage
}

// Locator собирает адрес строки вида «Лист!R12».
func Locator(sheet string, row int) string { return fmt.Sprintf("%s!R%d", sheet, row) }

// headerEndRow — последняя строка шапки: если ячейки шапки объединены на несколько строк
// (A4:A5), данные начинаются после самой нижней из них.
func (sd *sheetData) headerEndRow(headerRow int) int {
	end := headerRow
	for _, m := range sd.merges {
		if m.r1 == headerRow && m.r2 > end {
			end = m.r2
		}
	}
	return end
}

// ReadAnswerRows читает строки данных листа после шапки (headerRow — 1-based, cols — как в Detected.Columns).
// Пропускаются полностью пустые строки и строка нумерации колонок; картинки привязываются к строке якорной ячейки.
func (w *Workbook) ReadAnswerRows(sheet string, headerRow int, cols map[string]int) ([]AnswerRow, error) {
	sd, err := w.sheet(sheet)
	if err != nil {
		return nil, err
	}
	if headerRow < 1 || headerRow > len(sd.rows) {
		return nil, fmt.Errorf("%w: %d", ErrHeaderRowNumber, headerRow)
	}
	width := 0
	for _, idx := range cols {
		width = max(width, idx+1)
	}
	pics := w.picturesByRow(sheet)

	var out []AnswerRow
	for i := sd.headerEndRow(headerRow); i < len(sd.rows); i++ {
		row := sd.rows[i]
		if rowIsEmpty(row) || isNumberingRow(row) {
			continue
		}
		rowNo := i + 1
		ar := AnswerRow{
			Locator:      Locator(sheet, rowNo),
			RowNo:        rowNo,
			FormNo:       parseFormNo(cellAt(row, colIdx(cols, ColFormNo))),
			ExternalID:   strings.ToUpper(cellAt(row, colIdx(cols, ColExternalID))),
			QuestionText: cellAt(row, colIdx(cols, ColQuestion)),
			Ref:          cellAt(row, colIdx(cols, ColRef)),
			Answer:       cellAt(row, colIdx(cols, ColAnswer)),
			Raw:          padRow(row, max(width, len(row))),
			Images:       pics[rowNo],
		}
		out = append(out, ar)
	}
	return out, nil
}

// colIdx — индекс колонки по роли; отсутствие роли = -1.
func colIdx(cols map[string]int, role string) int {
	if v, ok := cols[role]; ok {
		return v
	}
	return -1
}
