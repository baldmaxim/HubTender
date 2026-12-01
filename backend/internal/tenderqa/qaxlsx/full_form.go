package qaxlsx

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Строки полной формы: 1–3 заголовок, 4 пустая, 5 шапка, 6 нумерация колонок, далее группы.
const (
	fullHeaderRow = 5
	fullNumberRow = 6
	fullFirstRow  = 7
	fullLastCol   = "E"
)

var fullHeaders = []string{"№", "Раздел, шифр, лист", "Вопросы участника тендера", "Ответ Заказчика", "Принятое решение"}

var fullWidths = []float64{6, 22, 70, 55, 45}

// Оценка символов в строке колонок «Ответ» и «Решение» (по ширине 55 и 45, как у «Вопроса»: 70 → 75).
const (
	fullAnswerCharsPerLine   = 59
	fullDecisionCharsPerLine = 48
)

// FullFormRow — вопрос полной формы.
type FullFormRow struct {
	FormNo   int
	Ref      string     // «раздел, шифр, лист»
	Text     string     // текст вопроса
	Note     string     // пояснение для заказчика (external_note)
	Answer   string     // текущий ответ заказчика
	Decision string     // принятое решение (decision_text)
	SentOn   *time.Time // дата направления; nil — «Не направлено»
	Images   []FormImage
}

// FullFormInput — данные полной формы «все вопросы и ответы» для заказчика.
type FullFormInput struct {
	Title         string // название объекта
	ObjectAddress string
	Rows          []FullFormRow
}

// BuildFullForm строит xlsx полной формы: заголовок, шапка из пяти колонок, нумерация колонок и
// группы вопросов по дате направления (по возрастанию даты; «Не направлено» — последней).
// Пишутся только строки и целые числа — формул нет.
func BuildFullForm(in FullFormInput) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", FormSheetName); err != nil {
		return nil, err
	}
	sh := FormSheetName
	st, err := newFullStyles(f)
	if err != nil {
		return nil, err
	}

	for i, w := range fullWidths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetColWidth(sh, col, col, w); err != nil {
			return nil, err
		}
	}
	if err := writeFullTitle(f, sh, in, st); err != nil {
		return nil, err
	}
	for i, h := range fullHeaders {
		hc, _ := excelize.CoordinatesToCellName(i+1, fullHeaderRow)
		nc, _ := excelize.CoordinatesToCellName(i+1, fullNumberRow)
		if err := setStr(f, sh, hc, h, st.header); err != nil {
			return nil, err
		}
		if err := f.SetCellInt(sh, nc, int64(i+1)); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sh, nc, nc, st.numbers); err != nil {
			return nil, err
		}
	}
	if err := f.SetRowHeight(sh, fullHeaderRow, 32); err != nil {
		return nil, err
	}

	r := fullFirstRow
	for gi, g := range groupBySentDate(in.Rows) {
		if err := writeFullGroupRow(f, sh, r, gi+1, g.label, st); err != nil {
			return nil, err
		}
		r++
		for _, row := range g.rows {
			if err := writeFullRow(f, sh, r, row, st); err != nil {
				return nil, err
			}
			r++
		}
	}

	if err := f.SetPanes(sh, &excelize.Panes{
		Freeze: true, YSplit: fullNumberRow, TopLeftCell: fmt.Sprintf("A%d", fullFirstRow), ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: fmt.Sprintf("A%d", fullFirstRow), ActiveCell: fmt.Sprintf("A%d", fullFirstRow), Pane: "bottomLeft"}},
	}); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func setStr(f *excelize.File, sh, cell, v string, style int) error {
	if err := f.SetCellStr(sh, cell, v); err != nil {
		return err
	}
	return f.SetCellStyle(sh, cell, cell, style)
}

type fullStyles struct{ title, header, numbers, group, groupText, no, left, center int }

func newFullStyles(f *excelize.File) (fullStyles, error) {
	border := []excelize.Border{
		{Type: "left", Color: "808080", Style: 1}, {Type: "right", Color: "808080", Style: 1},
		{Type: "top", Color: "808080", Style: 1}, {Type: "bottom", Color: "808080", Style: 1},
	}
	fill := func(c string) excelize.Fill { return excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{c}} }
	wrap := func(h string) *excelize.Alignment {
		return &excelize.Alignment{WrapText: true, Vertical: "top", Horizontal: h}
	}
	middle := &excelize.Alignment{WrapText: true, Vertical: "center", Horizontal: "center"}
	var st fullStyles
	var err error
	for _, it := range []struct {
		dst *int
		sty excelize.Style
	}{
		{&st.title, excelize.Style{Font: &excelize.Font{Bold: true, Family: "Times New Roman", Size: 12}, Alignment: middle}},
		{&st.header, excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Border: border, Fill: fill("595959"), Alignment: middle}},
		{&st.numbers, excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Border: border, Fill: fill("808080"), Alignment: middle}},
		{&st.group, excelize.Style{Border: border, Fill: fill("B4C6E7"), Alignment: wrap("center")}},
		{&st.groupText, excelize.Style{Font: &excelize.Font{Bold: true}, Border: border, Fill: fill("B4C6E7"), Alignment: wrap("left")}},
		{&st.no, excelize.Style{Border: border, Alignment: wrap("center")}},
		{&st.left, excelize.Style{Border: border, Alignment: wrap("left")}},
		{&st.center, excelize.Style{Border: border, Alignment: wrap("center")}},
	} {
		sty := it.sty
		if *it.dst, err = f.NewStyle(&sty); err != nil {
			return st, err
		}
	}
	return st, nil
}

// writeFullTitle пишет строки 1–3 (объединены по A:E, по центру) и оставляет строку 4 пустой.
func writeFullTitle(f *excelize.File, sh string, in FullFormInput, st fullStyles) error {
	lines := []string{
		"Вопросы по тендеру на выполнение комплекса проектных, строительных, строительно-монтажных работ по строительству Объекта:",
		"«" + strings.TrimSpace(CleanText(in.Title)) + "»",
		"Расположенного по адресу: " + strings.TrimSpace(CleanText(in.ObjectAddress)),
	}
	for i, text := range lines {
		cell := fmt.Sprintf("A%d", i+1)
		if err := f.SetCellStr(sh, cell, truncateRunes(text, MaxCellRunes)); err != nil {
			return err
		}
		if err := f.MergeCell(sh, cell, fmt.Sprintf("%s%d", fullLastCol, i+1)); err != nil {
			return err
		}
		if err := f.SetCellStyle(sh, cell, cell, st.title); err != nil {
			return err
		}
	}
	// Объединённые ячейки не подгоняют высоту сами: заголовок может занять две строки.
	if err := f.SetRowHeight(sh, 1, 32); err != nil {
		return err
	}
	return f.SetRowHeight(sh, 2, 20)
}

type fullGroup struct {
	label string
	rows  []FullFormRow
}

// groupBySentDate делит строки по дате направления; порядок строк внутри группы сохраняется.
func groupBySentDate(rows []FullFormRow) []fullGroup {
	byDate := map[string]*fullGroup{}
	var keys []string
	var unsent []FullFormRow
	for _, row := range rows {
		if row.SentOn == nil {
			unsent = append(unsent, row)
			continue
		}
		key := row.SentOn.Format("2006-01-02")
		g, ok := byDate[key]
		if !ok {
			g = &fullGroup{label: "Направлено " + row.SentOn.Format("02.01.2006")}
			byDate[key] = g
			keys = append(keys, key)
		}
		g.rows = append(g.rows, row)
	}
	sort.Strings(keys)
	out := make([]fullGroup, 0, len(keys)+1)
	for _, k := range keys {
		out = append(out, *byDate[k])
	}
	if len(unsent) > 0 {
		out = append(out, fullGroup{label: "Не направлено", rows: unsent})
	}
	return out
}

// writeFullGroupRow пишет голубую строку группы: A — номер группы, C — «Направлено ДД.ММ.ГГГГ».
func writeFullGroupRow(f *excelize.File, sh string, r, no int, label string, st fullStyles) error {
	for c := 1; c <= len(fullHeaders); c++ {
		cell, _ := excelize.CoordinatesToCellName(c, r)
		style := st.group
		if c == 3 {
			style = st.groupText
		}
		if err := f.SetCellStyle(sh, cell, cell, style); err != nil {
			return err
		}
	}
	a, _ := excelize.CoordinatesToCellName(1, r)
	if err := f.SetCellInt(sh, a, int64(no)); err != nil {
		return err
	}
	c, _ := excelize.CoordinatesToCellName(3, r)
	return f.SetCellStr(sh, c, label)
}

// textPoints — оценка высоты текста в колонке с charsPerLine символами в строке.
func textPoints(text string, charsPerLine int) float64 {
	lines := 0
	for _, l := range strings.Split(text, "\n") {
		lines += max(1, (len([]rune(l))+charsPerLine-1)/charsPerLine)
	}
	return float64(lines) * pointsPerLine
}

// writeFullRow пишет строку вопроса; картинки вопроса кладутся под текстом в колонке C.
func writeFullRow(f *excelize.File, sh string, r int, row FullFormRow, st fullStyles) error {
	text := CleanText(row.Text)
	if note := strings.TrimSpace(CleanText(row.Note)); note != "" {
		text += "\nПояснение: " + note
	}
	pics, extra := planPictures(row.Images, estimateTextPoints(text))
	if len(extra) > 0 {
		text += "\nВложение: " + strings.Join(extra, "\nВложение: ")
	}
	text = truncateRunes(text, MaxCellRunes)
	answer := truncateRunes(CleanText(row.Answer), MaxCellRunes)
	decision := truncateRunes(CleanText(row.Decision), MaxCellRunes)

	cell := func(col int) string { c, _ := excelize.CoordinatesToCellName(col, r); return c }
	if err := f.SetCellInt(sh, cell(1), int64(row.FormNo)); err != nil {
		return err
	}
	cells := []struct {
		col   int
		value string
		style int
	}{
		{1, "", st.no},
		{2, CleanText(row.Ref), st.center},
		{3, text, st.left},
		{4, answer, st.center},
		{5, decision, st.center},
	}
	for _, c := range cells {
		if c.col > 1 && c.value != "" {
			if err := f.SetCellStr(sh, cell(c.col), c.value); err != nil {
				return err
			}
		}
		if err := f.SetCellStyle(sh, cell(c.col), cell(c.col), c.style); err != nil {
			return err
		}
	}
	other := max(textPoints(answer, fullAnswerCharsPerLine), textPoints(decision, fullDecisionCharsPerLine))
	return placePictures(f, sh, r, cell(3), text, pics, other)
}
