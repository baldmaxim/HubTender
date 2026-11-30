package qamatch

import (
	"fmt"
	"sort"
	"strings"
)

// Результаты сопоставления (docs/TENDER_QA.md §6).
const (
	ResultExact     = "exact"
	ResultReview    = "review"
	ResultDuplicate = "duplicate"
	ResultError     = "error"
	ResultEmpty     = "empty"
)

// Направления вопросов.
const (
	DirectionOutgoing = "outgoing"
	DirectionIncoming = "incoming"
)

// Пороги и ограничения §6.
const (
	idTextMismatchThreshold = 0.6  // ID совпал, но текст ниже порога → review
	formTextExactThreshold  = 0.85 // пакет+№: текст совпал → exact
	candidateThreshold      = 0.5  // минимальный балл кандидата по тексту
	refBonus                = 0.1  // бонус за совпавший раздел/шифр
	maxCandidates           = 5
)

// ImportRow — строка ответа из Excel или фрагмент письма.
type ImportRow struct {
	ExternalID   string
	FormNo       *int
	QuestionText string
	Ref          string
	Answer       string
}

// PackageItem — строка неотменённого пакета тендера.
type PackageItem struct {
	ItemID        string
	PackageID     string
	PackageNumber int
	FormNo        int
	ExternalID    string
	QuestionID    string
	TextSnapshot  string
}

// Question — вопрос тендера.
type Question struct {
	ID        string
	Seq       int
	Text      string
	Ref       string
	Direction string
	Status    string
}

// ConfirmedAnswer — уже подтверждённый ответ вопроса (хэш нормализованного текста).
type ConfirmedAnswer struct {
	QuestionID string
	TextHash   string
}

// Candidate — кандидат при текстовом сопоставлении.
type Candidate struct {
	QuestionID string  `json:"question_id"`
	Seq        int     `json:"seq"`
	Score      float64 `json:"score"`
	Reason     string  `json:"reason"`
}

// MatchResult — итог сопоставления одной строки.
type MatchResult struct {
	Result              string
	Reason              string
	ProposedQuestionIDs []string
	PackageID           string
	Candidates          []Candidate
}

// Match сопоставляет строку с вопросами тендера строго в порядке §6.
// Результат не зависит от порядка элементов во входных срезах.
func Match(row ImportRow, knownPackageID string, items []PackageItem, questions []Question, answers []ConfirmedAnswer) MatchResult {
	if strings.TrimSpace(row.Answer) == "" {
		return MatchResult{Result: ResultEmpty, Reason: "Пустой ответ — вопрос остаётся открытым", PackageID: knownPackageID}
	}

	var res MatchResult
	switch {
	case row.ExternalID != "":
		res = matchByID(row, knownPackageID, items)
	case knownPackageID != "" && row.FormNo != nil:
		res = matchByForm(row, knownPackageID, items)
	default:
		res = matchByText(row, knownPackageID, questions)
	}

	// Шаг 4: дубль — у каждого предложенного вопроса уже есть такой же подтверждённый ответ.
	if len(res.ProposedQuestionIDs) > 0 && allHaveSameAnswer(res.ProposedQuestionIDs, TextHash(row.Answer), answers) {
		res.Result = ResultDuplicate
		res.Reason = "Такой ответ уже сохранён"
	}
	return res
}

// matchByID — шаг 1: поиск по ID строки среди items этого тендера.
func matchByID(row ImportRow, knownPackageID string, items []PackageItem) MatchResult {
	item, ok := findItemByExternalID(row.ExternalID, knownPackageID, items)
	if !ok {
		return MatchResult{Result: ResultError, Reason: "ID строки не найден в этом тендере", PackageID: knownPackageID}
	}
	res := MatchResult{
		Result:              ResultExact,
		Reason:              "Совпал ID строки",
		ProposedQuestionIDs: []string{item.QuestionID},
		PackageID:           item.PackageID,
	}
	if Normalize(row.QuestionText) != "" && Similarity(row.QuestionText, item.TextSnapshot) < idTextMismatchThreshold {
		res.Result = ResultReview
		res.Reason = "ID совпал, текст вопроса отличается"
	}
	return res
}

// findItemByExternalID: если пакет известен — сначала в нём, затем во всех.
func findItemByExternalID(externalID, knownPackageID string, items []PackageItem) (PackageItem, bool) {
	var fallback *PackageItem
	for i := range items {
		it := &items[i]
		if it.ExternalID != externalID {
			continue
		}
		if knownPackageID != "" && it.PackageID == knownPackageID {
			return *it, true
		}
		if fallback == nil || it.PackageNumber < fallback.PackageNumber {
			fallback = it
		}
	}
	if fallback == nil {
		return PackageItem{}, false
	}
	return *fallback, true
}

// matchByForm — шаг 2: пакет известен, задан номер строки формы.
func matchByForm(row ImportRow, packageID string, items []PackageItem) MatchResult {
	formNo := *row.FormNo
	pkgNumber, hasPkg := 0, false
	var found *PackageItem
	for i := range items {
		it := &items[i]
		if it.PackageID != packageID {
			continue
		}
		pkgNumber, hasPkg = it.PackageNumber, true
		if it.FormNo == formNo {
			found = it
		}
	}
	if found == nil {
		reason := fmt.Sprintf("В пакете нет вопроса № %d", formNo)
		if hasPkg {
			reason = fmt.Sprintf("В пакете %d нет вопроса № %d", pkgNumber, formNo)
		}
		return MatchResult{Result: ResultError, Reason: reason, PackageID: packageID}
	}
	res := MatchResult{
		ProposedQuestionIDs: []string{found.QuestionID},
		PackageID:           found.PackageID,
	}
	prefix := fmt.Sprintf("Пакет %d, № %d", found.PackageNumber, formNo)
	switch {
	case Normalize(row.QuestionText) == "":
		res.Result = ResultReview
		res.Reason = prefix + " (текст вопроса в форме отсутствует)"
	case Similarity(row.QuestionText, found.TextSnapshot) >= formTextExactThreshold:
		res.Result = ResultExact
		res.Reason = prefix + ", текст совпал"
	default:
		res.Result = ResultReview
		res.Reason = prefix + ", текст отличается"
	}
	return res
}

// matchByText — шаг 3: поиск по тексту среди исходящих вопросов.
func matchByText(row ImportRow, knownPackageID string, questions []Question) MatchResult {
	rowRef := Normalize(row.Ref)
	var cands []Candidate
	for _, q := range questions {
		if q.Direction == DirectionIncoming {
			continue
		}
		score := Similarity(row.QuestionText, q.Text)
		refMatch := rowRef != "" && Normalize(q.Ref) == rowRef
		if refMatch {
			score += refBonus
			if score > 1 {
				score = 1
			}
		}
		if score < candidateThreshold {
			continue
		}
		reason := fmt.Sprintf("Сходство текста %d %%", int(score*100+0.5))
		if refMatch {
			reason += ", совпал раздел"
		}
		cands = append(cands, Candidate{QuestionID: q.ID, Seq: q.Seq, Score: score, Reason: reason})
	}
	if len(cands) == 0 {
		return MatchResult{Result: ResultError, Reason: "Не найден вопрос", PackageID: knownPackageID}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		if cands[i].Seq != cands[j].Seq {
			return cands[i].Seq < cands[j].Seq
		}
		return cands[i].QuestionID < cands[j].QuestionID
	})
	if len(cands) > maxCandidates {
		cands = cands[:maxCandidates]
	}
	return MatchResult{
		Result:              ResultReview,
		Reason:              "Совпадение по тексту, нужен выбор",
		ProposedQuestionIDs: []string{cands[0].QuestionID},
		PackageID:           knownPackageID,
		Candidates:          cands,
	}
}

// allHaveSameAnswer — у каждого вопроса есть подтверждённый ответ с таким же хэшем.
func allHaveSameAnswer(questionIDs []string, hash string, answers []ConfirmedAnswer) bool {
	for _, qid := range questionIDs {
		ok := false
		for _, a := range answers {
			if a.QuestionID == qid && a.TextHash == hash {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
