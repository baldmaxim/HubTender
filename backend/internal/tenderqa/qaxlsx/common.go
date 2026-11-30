// Пакет qaxlsx — работа с Excel-файлами раздела «Вопросы и уточнения»
// (форма для заказчика, чтение ответного файла, разбор выгрузки Google Sheets).
// Без БД и HTTP; формулы не вычисляются и не записываются.
package qaxlsx

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// MaxCellRunes — предел длины текста в ячейке (в символах).
const MaxCellRunes = 32000

// RowImage — картинка, привязанная к строке листа.
// Cell — адрес якорной ячейки («F36»), Col — её колонка (0-based), Ext — расширение без точки в нижнем регистре.
type RowImage struct {
	Cell string
	Col  int
	Name string
	Ext  string
	Data []byte
}

// CleanText убирает управляющие символы (кроме \n и \t), приводит переводы строк к \n
// и обрезает текст до MaxCellRunes символов.
func CleanText(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case unicode.IsControl(r), r == 0xFFFE, r == 0xFFFF, r == 0xFEFF:
			// пропускаем
		default:
			b.WriteRune(r)
		}
	}
	return truncateRunes(b.String(), MaxCellRunes)
}

// truncateRunes обрезает строку до n символов (не байтов).
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// cellAt — безопасный доступ к ячейке строки (строки из Excel разной длины).
func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// padRow дополняет строку пустыми ячейками до width.
func padRow(row []string, width int) []string {
	out := make([]string, width)
	copy(out, row)
	return out
}

// rowIsEmpty — все ячейки строки пусты.
func rowIsEmpty(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

var reDigitsOnly = regexp.MustCompile(`^\d{1,9}$`)

// isNumberingRow — строка нумерации колонок: не меньше 3 непустых ячеек,
// все — целые, строго возрастают, начинаются с 1 (в образцах бывает 1,2,3,5,6,7,8).
func isNumberingRow(row []string) bool {
	count, prev := 0, 0
	for _, c := range row {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if !reDigitsOnly.MatchString(c) {
			return false
		}
		n, err := strconv.Atoi(c)
		if err != nil || n <= prev || (count == 0 && n != 1) {
			return false
		}
		prev = n
		count++
	}
	return count >= 3
}

// parseFormNo извлекает номер строки формы: «3», «3.0», «№ 3».
func parseFormNo(s string) *int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "№"))
	s = strings.TrimSuffix(s, ".0")
	s = strings.TrimSuffix(s, ".")
	if !reDigitsOnly.MatchString(strings.TrimSpace(s)) {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return nil
	}
	return &n
}

// headerWords — нормализованные слова заголовка колонки.
func headerWords(s string) []string {
	return strings.Fields(qamatch.Normalize(s))
}

// hasWordPrefix — среди слов есть слово, начинающееся с prefix.
func hasWordPrefix(words []string, prefix string) bool {
	for _, w := range words {
		if strings.HasPrefix(w, prefix) {
			return true
		}
	}
	return false
}

// hasWord — среди слов есть слово w целиком.
func hasWord(words []string, w string) bool {
	for _, x := range words {
		if x == w {
			return true
		}
	}
	return false
}

// isFormNoHeader — заголовок колонки номера: «№», «№ п/п», «N», «Номер».
func isFormNoHeader(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "№") {
		rest := headerWords(strings.TrimPrefix(s, "№"))
		if hasWordPrefix(rest, "вопрос") || hasWordPrefix(rest, "ответ") {
			return false
		}
		return len(rest) <= 2
	}
	words := headerWords(s)
	if len(words) == 0 || len(words) > 2 {
		return false
	}
	if words[0] == "n" || words[0] == "no" || words[0] == "номер" {
		return len(words) == 1 || words[1] == "п" || words[1] == "пп"
	}
	return false
}
