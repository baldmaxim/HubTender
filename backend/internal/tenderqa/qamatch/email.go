package qamatch

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// minGreetingRunes — приветствие до первого номера сохраняется отдельным фрагментом,
// только если в нём больше этого числа символов.
const minGreetingRunes = 40

// EmailFragment — часть письма, относящаяся к одному номеру вопроса.
// Index — порядковый номер фрагмента (с 1), используется в локаторе «frag:N».
type EmailFragment struct {
	Index  int
	FormNo *int
	Text   string
}

var (
	// «1.», «2)», «№3.», «№ 4)» — номер в начале строки + пробел после знака (§6).
	reNumbered = regexp.MustCompile(`^[ \t]*(?:№[ \t]*)?(\d{1,3})[.)](?:[ \t]+|$)`)
	// «Вопрос 4:», «Ответ № 5» (§6).
	reWordNumbered = regexp.MustCompile(`(?i)^[ \t]*(?:вопрос|ответ)[ \t]*(?:№[ \t]*)?(\d{1,3})`)
	// «№3 текст» — расширение §6: после «№» разделитель необязателен.
	reSignNumbered = regexp.MustCompile(`^[ \t]*№[ \t]*(\d{1,3})(?:[.):][ \t]*|[ \t]+|$)`)
	// Остаток служебной пунктуации после маркера в начале фрагмента.
	reMarkerTail = regexp.MustCompile(`^[ \t]*[:.)\-–—][ \t]*`)
)

// SplitEmail делит текст письма на фрагменты по строкам-маркерам номеров (§6).
// Без нумерации — один фрагмент на всё письмо. Пустые фрагменты отбрасываются.
func SplitEmail(text string) []EmailFragment {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	type part struct {
		formNo *int
		lines  []string
	}
	var parts []*part
	current := &part{} // текст до первого номера
	parts = append(parts, current)
	numbered := false

	for _, line := range lines {
		if n, rest, ok := matchMarker(line); ok {
			numbered = true
			current = &part{formNo: &n, lines: []string{rest}}
			parts = append(parts, current)
			continue
		}
		current.lines = append(current.lines, line)
	}

	var out []EmailFragment
	emit := func(formNo *int, body string) {
		out = append(out, EmailFragment{Index: len(out) + 1, FormNo: formNo, Text: body})
	}

	if !numbered {
		if body := strings.TrimSpace(strings.Join(parts[0].lines, "\n")); body != "" {
			emit(nil, body)
		}
		return out
	}
	for i, p := range parts {
		body := strings.TrimSpace(strings.Join(p.lines, "\n"))
		if body == "" {
			continue
		}
		if i == 0 && utf8.RuneCountInString(body) <= minGreetingRunes {
			continue // короткое приветствие отбрасываем
		}
		emit(p.formNo, body)
	}
	return out
}

// matchMarker распознаёт строку-маркер и возвращает номер и остаток строки после маркера.
func matchMarker(line string) (int, string, bool) {
	for _, re := range []*regexp.Regexp{reNumbered, reWordNumbered, reSignNumbered} {
		m := re.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		if m[3] < len(line) && line[m[3]] >= '0' && line[m[3]] <= '9' {
			continue // число длиннее трёх цифр — не номер вопроса
		}
		n, err := strconv.Atoi(line[m[2]:m[3]])
		if err != nil {
			continue
		}
		rest := line[m[1]:]
		if re != reNumbered { // у нумерации «1.» знак уже съеден регуляркой
			rest = reMarkerTail.ReplaceAllString(rest, "")
		}
		return n, rest, true
	}
	return 0, "", false
}
