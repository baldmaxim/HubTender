package qaxlsx

import "strings"

// Ключи колонок ответной формы.
const (
	ColFormNo     = "form_no"
	ColExternalID = "external_id"
	ColQuestion   = "question"
	ColRef        = "ref"
	ColAnswer     = "answer"
)

// headerScanRows — в скольких первых строках листа ищется шапка (§5).
const headerScanRows = 15

// previewRows — сколько строк листа отдаётся в предпросмотр.
const previewRows = 12

// Detected — результат автоопределения шапки. HeaderRow 1-based (0 — не найдена);
// Columns — индексы колонок 0-based, -1 если колонки нет; ключи заданы всегда.
type Detected struct {
	HeaderRow int
	Columns   map[string]int
}

// SheetPreview — предпросмотр листа для выбора шапки и колонок.
type SheetPreview struct {
	Name     string
	Rows     [][]string
	Detected Detected
}

// SheetsPreview — по каждому листу первые 12 строк и автоопределённая шапка.
func (w *Workbook) SheetsPreview() []SheetPreview {
	out := make([]SheetPreview, 0, len(w.names))
	for _, name := range w.names {
		rows := w.sheets[name].rows
		n := min(len(rows), previewRows)
		width := 0
		for _, r := range rows[:n] {
			width = max(width, len(r))
		}
		prev := make([][]string, n)
		for i := 0; i < n; i++ {
			prev[i] = padRow(rows[i], width)
		}
		out = append(out, SheetPreview{Name: name, Rows: prev, Detected: detectAnswerHeader(rows)})
	}
	return out
}

// emptyColumns — карта колонок «ничего не найдено».
func emptyColumns() map[string]int {
	return map[string]int{ColFormNo: -1, ColExternalID: -1, ColQuestion: -1, ColRef: -1, ColAnswer: -1}
}

// detectAnswerHeader ищет в первых 15 строках строку с колонками «Вопрос» и «Ответ».
func detectAnswerHeader(rows [][]string) Detected {
	for i := 0; i < len(rows) && i < headerScanRows; i++ {
		cols := classifyAnswerHeader(rows[i])
		if cols[ColQuestion] >= 0 && cols[ColAnswer] >= 0 {
			return Detected{HeaderRow: i + 1, Columns: cols}
		}
	}
	return Detected{Columns: emptyColumns()}
}

// classifyAnswerHeader сопоставляет ячейки строки ролям колонок; каждая ячейка получает не больше одной роли,
// при повторе роли берётся первая колонка слева.
func classifyAnswerHeader(row []string) map[string]int {
	cols := emptyColumns()
	assign := func(role string, idx int) {
		if cols[role] < 0 {
			cols[role] = idx
		}
	}
	for i, raw := range row {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		words := headerWords(raw)
		switch {
		case isFormNoHeader(raw):
			assign(ColFormNo, i)
		case hasWord(words, "id") || hasWordPrefix(words, "идентификатор"):
			assign(ColExternalID, i)
		case hasWordPrefix(words, "ответствен") || hasWord(words, "дата") || hasWordPrefix(words, "решени"):
			// «Ответственный», «Дата получения ответа», «Принятое решение» — не ответ заказчика.
		case len(words) > 0 && strings.HasPrefix(words[0], "ответ"):
			assign(ColAnswer, i)
		case hasWordPrefix(words, "вопрос"):
			assign(ColQuestion, i)
		case hasWordPrefix(words, "ответ"):
			assign(ColAnswer, i)
		case hasWordPrefix(words, "раздел") || hasWordPrefix(words, "шифр"):
			assign(ColRef, i)
		}
	}
	return cols
}
