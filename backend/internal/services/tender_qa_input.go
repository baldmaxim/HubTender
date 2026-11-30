package services

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Разбор и очистка полей тела запроса «Вопросов и уточнений».

type qaFieldKind int

const (
	qaKText    qaFieldKind = iota // строка или null; пусто → NULL
	qaKTextReq                    // непустая строка
	qaKUUID                       // uuid, null или "" → NULL
	qaKBool                       // булево
	qaKEnum                       // строка из набора
)

type qaFieldSpec struct {
	Kind qaFieldKind
	Max  int      // предел длины в символах (текст)
	Enum []string // допустимые значения (qaKEnum)
}

const (
	qaMaxText  = 32000 // предел ячейки Excel
	qaMaxShort = 500
	qaMaxNote  = 10000
)

func qaValidation(format string, args ...any) *repository.QAError {
	return repository.NewQAError(repository.QACodeValidation, fmt.Sprintf(format, args...))
}

// QACleanText приводит пользовательский текст к безопасному виду: валидный UTF-8,
// без NUL и управляющих символов (кроме \n и \t), \r\n → \n, пробелы по краям срезаны.
func QACleanText(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r == '\r':
			return '\n'
		case unicode.IsControl(r), r == '￾', r == '￿', r == ' ', r == ' ':
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// parseQAFields разбирает известные поля тела по спецификации; лишние ключи игнорируются.
// Отсутствующий ключ в результат не попадает; null/пусто для nullable-полей → nil.
func parseQAFields(raw map[string]json.RawMessage, spec map[string]qaFieldSpec) (map[string]any, error) {
	out := make(map[string]any, len(raw))
	for key, fs := range spec {
		v, present := raw[key]
		if !present {
			continue
		}
		isNull := string(v) == "null"
		switch fs.Kind {
		case qaKBool:
			var b bool
			if err := json.Unmarshal(v, &b); err != nil || isNull {
				return nil, qaValidation("Поле %s: ожидается true или false", key)
			}
			out[key] = b
		case qaKText, qaKTextReq, qaKUUID, qaKEnum:
			var s string
			if isNull {
				if fs.Kind == qaKTextReq || fs.Kind == qaKEnum {
					return nil, qaValidation("Поле %s обязательно", key)
				}
			} else if err := json.Unmarshal(v, &s); err != nil {
				return nil, qaValidation("Поле %s: ожидается строка", key)
			}
			s = QACleanText(s)
			if s == "" {
				if fs.Kind == qaKTextReq || fs.Kind == qaKEnum {
					return nil, qaValidation("Поле %s не может быть пустым", key)
				}
				out[key] = nil
				continue
			}
			if fs.Max > 0 && utf8.RuneCountInString(s) > fs.Max {
				return nil, qaValidation("Поле %s длиннее %d символов", key, fs.Max)
			}
			switch fs.Kind {
			case qaKUUID:
				if !repository.IsQAUUID(s) {
					return nil, qaValidation("Поле %s: ожидается UUID", key)
				}
				s = strings.ToLower(s)
			case qaKEnum:
				ok := false
				for _, e := range fs.Enum {
					ok = ok || e == s
				}
				if !ok {
					return nil, qaValidation("Поле %s: недопустимое значение", key)
				}
			}
			out[key] = s
		}
	}
	return out, nil
}

// ParseQARowVersion достаёт обязательный row_version (целое ≥ 1).
func ParseQARowVersion(raw map[string]json.RawMessage) (int, error) {
	v, ok := raw["row_version"]
	if !ok {
		return 0, qaValidation("Поле row_version обязательно")
	}
	var n int
	if err := json.Unmarshal(v, &n); err != nil || n < 1 {
		return 0, qaValidation("Поле row_version: ожидается целое число ≥ 1")
	}
	return n, nil
}

var qaQuestionFieldSpec = map[string]qaFieldSpec{
	"text":               {Kind: qaKTextReq, Max: qaMaxText},
	"responsible_id":     {Kind: qaKUUID},
	"section":            {Kind: qaKText, Max: qaMaxShort},
	"doc_cipher":         {Kind: qaKText, Max: qaMaxShort},
	"doc_sheet":          {Kind: qaKText, Max: qaMaxShort},
	"basis":              {Kind: qaKText, Max: 5000},
	"doc_link":           {Kind: qaKText, Max: 2000},
	"external_note":      {Kind: qaKText, Max: qaMaxNote},
	"internal_note":      {Kind: qaKText, Max: qaMaxNote},
	"parent_question_id": {Kind: qaKUUID},
	"client_position_id": {Kind: qaKUUID},
}

var qaExternalFields = map[string]bool{
	"text": true, "section": true, "doc_cipher": true, "doc_sheet": true, "basis": true, "external_note": true,
}

var qaVersionFieldSpec = map[string]qaFieldSpec{
	"text":          {Kind: qaKTextReq, Max: qaMaxText},
	"section":       {Kind: qaKText, Max: qaMaxShort},
	"doc_cipher":    {Kind: qaKText, Max: qaMaxShort},
	"doc_sheet":     {Kind: qaKText, Max: qaMaxShort},
	"basis":         {Kind: qaKText, Max: 5000},
	"external_note": {Kind: qaKText, Max: qaMaxNote},
}

var qaDecisionFieldSpec = map[string]qaFieldSpec{
	"decision_text":     {Kind: qaKText, Max: qaMaxText},
	"acknowledged":      {Kind: qaKBool},
	"accounted_in_calc": {Kind: qaKBool},
	"accounted_note":    {Kind: qaKText, Max: 2000},
}

var qaClarificationFieldSpec = map[string]qaFieldSpec{
	"kind":           {Kind: qaKEnum, Enum: []string{"tz_edit", "calc_check"}},
	"section":        {Kind: qaKTextReq, Max: qaMaxShort},
	"appendix":       {Kind: qaKText, Max: 1000},
	"clause":         {Kind: qaKText, Max: 1000},
	"original_text":  {Kind: qaKText, Max: qaMaxText},
	"proposed_text":  {Kind: qaKText, Max: qaMaxText},
	"rationale":      {Kind: qaKText, Max: qaMaxText},
	"required_text":  {Kind: qaKText, Max: qaMaxText},
	"document_ref":   {Kind: qaKText, Max: 1000},
	"responsible_id": {Kind: qaKUUID},
	"exec_status":    {Kind: qaKEnum, Enum: []string{"open", "in_progress", "done", "not_needed"}},
	"note":           {Kind: qaKText, Max: qaMaxNote},
	"pricing_note":   {Kind: qaKText, Max: qaMaxNote},
	"legend":         {Kind: qaKText, Max: 2000},
}

// qaFieldNames — отсортированные имена полей (для журнала).
func qaFieldNames(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// qaSpecWithout возвращает копию спецификации без указанных ключей.
func qaSpecWithout(spec map[string]qaFieldSpec, drop ...string) map[string]qaFieldSpec {
	out := make(map[string]qaFieldSpec, len(spec))
	for k, v := range spec {
		out[k] = v
	}
	for _, k := range drop {
		delete(out, k)
	}
	return out
}
