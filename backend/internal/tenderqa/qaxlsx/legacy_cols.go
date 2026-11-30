package qaxlsx

import (
	"strings"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

// legacyHeaderScanRows — в скольких первых строках листа ищется шапка выгрузки.
const legacyHeaderScanRows = 10

// Роли колонок листов выгрузки.
const (
	lcNumber      = "number"
	lcResponsible = "responsible"
	lcDate        = "date"
	lcAnswerDate  = "answer_date"
	lcRef         = "ref"
	lcBasis       = "basis"
	lcQuestion    = "question"
	lcAnswer      = "answer"
	lcDecision    = "decision"
	lcAppendix    = "appendix"
	lcOriginal    = "original"
	lcProposed    = "proposed"
	lcRationale   = "rationale"
	lcPricing     = "pricing"
	lcLegend      = "legend"
	lcSection     = "section"
	lcNote        = "note"
	lcRequired    = "required"
	lcStatus      = "status"
)

type colRule struct {
	role  string
	match func(raw string, words []string) bool
}

// classifyByRules сопоставляет ячейки шапки ролям: ячейка получает первую подошедшую роль,
// роль — первую (левую) колонку.
func classifyByRules(row []string, rules []colRule) map[string]int {
	cols := map[string]int{}
	for i, raw := range row {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		words := headerWords(raw)
		for _, r := range rules {
			if r.match(raw, words) {
				if _, taken := cols[r.role]; !taken {
					cols[r.role] = i
				}
				break
			}
		}
	}
	return cols
}

func wordPrefix(role, prefix string) colRule {
	return colRule{role, func(_ string, w []string) bool { return hasWordPrefix(w, prefix) }}
}

var numberRule = colRule{lcNumber, func(raw string, _ []string) bool { return isFormNoHeader(raw) }}

// Правила идут от специфичных к общим («Дата получения ответа» раньше «Ответ…»).
var qaRules = []colRule{
	numberRule,
	wordPrefix(lcResponsible, "ответствен"),
	{lcAnswerDate, func(_ string, w []string) bool {
		return hasWord(w, "дата") && (hasWordPrefix(w, "получен") || hasWordPrefix(w, "ответ"))
	}},
	{lcDate, func(_ string, w []string) bool { return hasWord(w, "дата") }},
	wordPrefix(lcDecision, "решени"),
	wordPrefix(lcQuestion, "вопрос"),
	wordPrefix(lcAnswer, "ответ"),
	wordPrefix(lcRef, "раздел"),
	wordPrefix(lcRef, "шифр"),
	wordPrefix(lcBasis, "основани"),
}

var tzRules = []colRule{
	numberRule,
	wordPrefix(lcProposed, "редакци"),
	wordPrefix(lcAppendix, "приложени"),
	{lcOriginal, func(_ string, w []string) bool {
		return hasWordPrefix(w, "наименовани") && hasWord(w, "тз")
	}},
	wordPrefix(lcRationale, "обоснован"),
	wordPrefix(lcResponsible, "ответствен"),
	wordPrefix(lcPricing, "ценообразован"),
	wordPrefix(lcLegend, "обозначен"),
}

var stuRules = []colRule{
	numberRule,
	wordPrefix(lcSection, "раздел"),
	wordPrefix(lcOriginal, "требовани"),
	wordPrefix(lcRationale, "обоснован"),
	wordPrefix(lcNote, "комментар"),
	wordPrefix(lcResponsible, "ответствен"),
}

var calcRules = []colRule{
	numberRule,
	wordPrefix(lcRequired, "наименовани"),
	wordPrefix(lcRationale, "обоснован"),
	wordPrefix(lcResponsible, "ответствен"),
	wordPrefix(lcStatus, "статус"),
}

// legacyLayout — распознанная шапка листа.
type legacyLayout struct {
	kind           string
	headerRow      int // 1-based
	cols           map[string]int
	questionHeader string // текст заголовка колонки вопроса (для направления)
}

func (l legacyLayout) col(role string) int {
	if v, ok := l.cols[role]; ok {
		return v
	}
	return -1
}

// detectLegacyLayout ищет в первых 10 строках шапку и определяет тип листа (§8).
func detectLegacyLayout(rows [][]string) legacyLayout {
	for i := 0; i < len(rows) && i < legacyHeaderScanRows; i++ {
		row := rows[i]
		joined := make([]string, len(row))
		for j, c := range row {
			joined[j] = qamatch.Normalize(c)
		}
		has := func(sub string) bool {
			for _, c := range joined {
				if strings.Contains(c, sub) {
					return true
				}
			}
			return false
		}
		hasSTU := false
		for _, c := range joined {
			if hasWord(strings.Fields(c), "сту") && strings.Contains(c, "требования") {
				hasSTU = true
			}
		}
		switch {
		case has("редакция су"):
			return legacyLayout{kind: SheetTZEdit, headerRow: i + 1, cols: classifyByRules(row, tzRules)}
		case hasSTU:
			return legacyLayout{kind: SheetSTU, headerRow: i + 1, cols: classifyByRules(row, stuRules)}
		case has("наименование работ") && has("статус выполнения"):
			return legacyLayout{kind: SheetCalcCheck, headerRow: i + 1, cols: classifyByRules(row, calcRules)}
		}
		cols := classifyByRules(row, qaRules)
		_, hasQ := cols[lcQuestion]
		_, hasA := cols[lcAnswer]
		_, hasD := cols[lcDecision]
		if hasQ && (hasA || hasD) {
			return legacyLayout{kind: SheetQA, headerRow: i + 1, cols: cols, questionHeader: strings.TrimSpace(row[cols[lcQuestion]])}
		}
	}
	return legacyLayout{kind: SheetUnknown}
}

// detectDirection определяет направление листа QA (§8): «Вопрос(ы) Заказчика» → incoming;
// лист «Вопросы» с «Вопросы участника тендера» → outgoing; «Доп вопросы» и «вопросы других участников» → incoming
// (чужие вопросы, пересланные заказчиком; в очередь отправки не попадают); иначе направление выбирает координатор.
func detectDirection(sheetName, questionHeader string) (direction string, required bool) {
	words := headerWords(questionHeader)
	switch {
	case isExtraQuestionsSheet(sheetName, questionHeader):
		return DirIncoming, false
	case hasWordPrefix(words, "заказчик") && !hasWordPrefix(words, "участник"):
		return DirIncoming, false
	case qamatch.Normalize(sheetName) == "вопросы" && hasWordPrefix(words, "участник"):
		return DirOutgoing, false
	default:
		return "", true
	}
}

// isExtraQuestionsSheet — лист «Доп вопросы» (имя без пробелов/точек/дефисов содержит «допвопрос»)
// либо «других участник» в имени листа или заголовке колонки вопроса.
func isExtraQuestionsSheet(sheetName, questionHeader string) bool {
	compact := strings.ReplaceAll(qamatch.Normalize(sheetName), " ", "")
	if strings.Contains(compact, "допвопрос") {
		return true
	}
	return strings.Contains(qamatch.Normalize(sheetName), "других участник") ||
		strings.Contains(qamatch.Normalize(questionHeader), "других участник")
}
