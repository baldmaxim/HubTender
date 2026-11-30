package services

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
	"github.com/su10/hubtender/backend/internal/tenderqa/qaxlsx"
)

// Построение строк предпросмотра: сопоставление через qamatch.Match с данными ТОЛЬКО этого тендера.

const (
	qaCandidateTextRunes = 200
	qaPlaceholderSuffix  = " (ответ — только изображение)"
)

var qaPackageIDRe = regexp.MustCompile(`TH-P-[A-Z0-9]{8}`)

// qaResolvePackage выбирает пакет строки: явный package_id (чужой/отменённый — 422), иначе распознанный
// public_id (чужой или отменённый — игнорируется, причина уходит в note).
func qaResolvePackage(mc *repository.QAMatchContext, explicitID, detectedPublicID string) (id, note string, err error) {
	if explicitID != "" {
		for _, p := range mc.Packages {
			if p.ID == explicitID {
				if p.Status == repository.QAPackageCancelled {
					return "", "", qaValidation("Пакет №%d отменён", p.Number)
				}
				return p.ID, "", nil
			}
		}
		return "", "", qaValidation("Пакет не найден в этом тендере")
	}
	if detectedPublicID == "" {
		return "", "", nil
	}
	for _, p := range mc.Packages {
		if p.PublicID == detectedPublicID {
			if p.Status == repository.QAPackageCancelled {
				return "", fmt.Sprintf("Пакет №%d (%s) отменён — ID пакета в файле игнорирован", p.Number, p.PublicID), nil
			}
			return p.ID, "", nil
		}
	}
	return "", fmt.Sprintf("ID пакета %s не относится к этому тендеру — игнорирован", detectedPublicID), nil
}

func qaTruncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// qaMatchRow сопоставляет строку и переводит кандидатов в JSON-вид (с текстом вопроса).
func qaMatchRow(mc *repository.QAMatchContext, texts map[string]string, pkgID string, row qamatch.ImportRow) (qamatch.MatchResult, []repository.QAImportCandidate) {
	m := qamatch.Match(row, pkgID, mc.Items, mc.Questions, mc.Answers)
	cands := make([]repository.QAImportCandidate, 0, len(m.Candidates))
	for _, c := range m.Candidates {
		cands = append(cands, repository.QAImportCandidate{
			QuestionID: c.QuestionID, Seq: c.Seq, Score: c.Score, Reason: c.Reason,
			Text: qaTruncateRunes(texts[c.QuestionID], qaCandidateTextRunes),
		})
	}
	return m, cands
}

func qaQuestionTexts(mc *repository.QAMatchContext) map[string]string {
	out := make(map[string]string, len(mc.Questions))
	for _, q := range mc.Questions {
		out[q.ID] = q.Text
	}
	return out
}

// qaBuildXlsxDrafts строит строки из ответного Excel. Картинки берутся из всех колонок, кроме колонки
// вопроса (в ней стоят картинки нашей же формы). Строка только с картинкой: ответ «(см. изображение)»,
// результат review (не empty), привязка автоматически не подтверждается.
func qaBuildXlsxDrafts(rows []qaxlsx.AnswerRow, sheet string, questionCol int, mc *repository.QAMatchContext, pkgID string) []repository.QAImportRowDraft {
	texts := qaQuestionTexts(mc)
	out := make([]repository.QAImportRowDraft, 0, len(rows))
	for _, ar := range rows {
		answer := QACleanText(ar.Answer)
		images := qaRowImages(ar, sheet, questionCol)
		placeholder := answer == "" && len(images) > 0
		if placeholder {
			answer = repository.QAImagePlaceholder
		}
		mrow := qamatch.ImportRow{
			ExternalID: strings.TrimSpace(ar.ExternalID), FormNo: ar.FormNo,
			QuestionText: QACleanText(ar.QuestionText), Ref: QACleanText(ar.Ref), Answer: answer,
		}
		m, cands := qaMatchRow(mc, texts, pkgID, mrow)
		reason, binding := m.Reason, m.Result == qamatch.ResultExact
		if placeholder {
			binding = false
			switch m.Result {
			case qamatch.ResultExact, qamatch.ResultDuplicate:
				m.Result = qamatch.ResultReview
				reason += qaPlaceholderSuffix
			}
		}
		raw, _ := json.Marshal(ar.Raw)
		out = append(out, repository.QAImportRowDraft{
			Locator: ar.Locator, Raw: raw, FormNo: ar.FormNo, ExternalID: mrow.ExternalID,
			QuestionText: mrow.QuestionText, RefText: mrow.Ref, AnswerText: answer, PackageID: m.PackageID,
			Proposed: m.ProposedQuestionIDs, Candidates: cands, Result: m.Result, Reason: reason,
			Binding: binding, Images: images,
		})
	}
	return out
}

func qaRowImages(ar qaxlsx.AnswerRow, sheet string, questionCol int) []repository.QAImportImage {
	var out []repository.QAImportImage
	for _, img := range ar.Images {
		if img.Col == questionCol || len(img.Data) == 0 {
			continue
		}
		mime := QADetectMime(img.Data)
		if mime == "application/octet-stream" {
			mime = qaxlsx.MimeByExt(img.Ext)
		}
		out = append(out, repository.QAImportImage{
			FileName: QASanitizeFileName(img.Name), Mime: mime, SHA256: qaSHA256Hex(img.Data), Content: img.Data,
			Origin: "xlsx:" + sheet + "!" + img.Cell,
		})
	}
	return out
}

// qaBuildEmailDrafts строит строки из фрагментов письма. В QuestionText для сопоставления уходит текст
// фрагмента (ответ нередко цитирует вопрос) — но только когда нет пары «пакет + номер»: при ней
// выбор идёт по номеру, и текст ответа не должен сравниваться с текстом вопроса.
func qaBuildEmailDrafts(frags []qamatch.EmailFragment, mc *repository.QAMatchContext, pkgID string) []repository.QAImportRowDraft {
	texts := qaQuestionTexts(mc)
	out := make([]repository.QAImportRowDraft, 0, len(frags))
	for _, f := range frags {
		qtext := f.Text
		if pkgID != "" && f.FormNo != nil {
			qtext = ""
		}
		m, cands := qaMatchRow(mc, texts, pkgID, qamatch.ImportRow{FormNo: f.FormNo, QuestionText: qtext, Answer: f.Text})
		raw, _ := json.Marshal([]string{f.Text})
		out = append(out, repository.QAImportRowDraft{
			Locator: fmt.Sprintf("frag:%d", f.Index), Raw: raw, FormNo: f.FormNo, AnswerText: f.Text,
			PackageID: m.PackageID, Proposed: m.ProposedQuestionIDs, Candidates: cands,
			Result: m.Result, Reason: m.Reason, Binding: m.Result == qamatch.ResultExact,
		})
	}
	return out
}

var qaMomentLayouts = []string{
	"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04",
	"2006-01-02", "02.01.2006 15:04", "02.01.2006",
}

// parseQAMoment разбирает момент времени: RFC 3339 или без зоны (тогда — московское время).
func parseQAMoment(field, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t, nil
	}
	for _, layout := range qaMomentLayouts {
		if t, err := time.ParseInLocation(layout, raw, qaMSK); err == nil {
			return &t, nil
		}
	}
	return nil, qaValidation("Поле %s: ожидается дата или дата со временем", field)
}
