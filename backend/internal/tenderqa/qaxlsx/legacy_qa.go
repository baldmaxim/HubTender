package qaxlsx

import (
	"fmt"
	"strings"

	"github.com/su10/hubtender/backend/internal/tenderqa/qamatch"
)

const (
	reviewNoNumber = "Нет номера в таблице"
	acknowledgedRU = "принято к сведению"
)

// groupFromRow распознаёт групповую строку: кроме № заполнена одна ячейка с текстом
// «Направлено …» или «Будет направлено …» (§8).
func groupFromRow(row []string, numCol int) (label string, sent bool, ok bool) {
	var texts []string
	for i, c := range row {
		if i == numCol || strings.TrimSpace(c) == "" {
			continue
		}
		texts = append(texts, strings.TrimSpace(c))
	}
	if len(texts) != 1 {
		return "", false, false
	}
	norm := qamatch.Normalize(texts[0])
	switch {
	case strings.HasPrefix(norm, "будет направлен"):
		return texts[0], false, true
	case strings.HasPrefix(norm, "направлен"):
		return texts[0], true, true
	}
	return "", false, false
}

// qaReader — состояние разбора одного листа QA.
type qaReader struct {
	w    *Workbook
	name string
	lay  legacyLayout
	sd   *sheetData
	pics map[int][]RowImage
	sh   *LegacySheet
	recs []*LegacyQuestion
	last *LegacyQuestion
	dis  []Disputed
}

// parseQASheet разбирает лист «вопрос — ответ — решение» и дописывает записи в res.
func (w *Workbook) parseQASheet(name string, sd *sheetData, lay legacyLayout, sh *LegacySheet, res *LegacyResult) {
	r := &qaReader{w: w, name: name, lay: lay, sd: sd, pics: w.picturesByRow(name), sh: sh}
	numCol := lay.col(lcNumber)
	group := 0

	for i := sd.headerEndRow(lay.headerRow); i < len(sd.rows); i++ {
		row := sd.rows[i]
		rowNo := i + 1
		if rowIsEmpty(row) || isNumberingRow(row) {
			continue
		}
		if label, sent, ok := groupFromRow(row, numCol); ok {
			group++
			g := LegacyGroup{Index: group, Sent: sent, Label: label, Row: rowNo}
			if sent {
				g.SentDate, _ = parseLegacyDate(label)
			}
			sh.Groups = append(sh.Groups, g)
			r.last = nil // продолжение не переходит через границу группы
			continue
		}
		r.readRow(row, rowNo, group)
	}
	r.finalize(res)
}

// cellDate читает дату из ячейки: сырое значение (серийное число) или текст dd.mm.yyyy.
func (r *qaReader) cellDate(row []string, rowNo, col int) (string, string) {
	if col < 0 {
		return "", ""
	}
	raw := r.w.rawValue(r.name, rowNo, col+1)
	if strings.TrimSpace(raw) == "" {
		raw = cellAt(row, col)
	}
	return strings.TrimSpace(raw), cellAt(row, col)
}

func (r *qaReader) readRow(row []string, rowNo, group int) {
	lay := r.lay
	get := func(role string) string { return CleanText(strings.TrimSpace(cellAt(row, lay.col(role)))) }
	numStr := normalizeNumber(cellAt(row, lay.col(lcNumber)))

	q := &LegacyQuestion{
		Sheet: r.name, Row: rowNo, Number: numStr, GroupIndex: group,
		Responsible: get(lcResponsible), Ref: get(lcRef), Basis: get(lcBasis),
		Text: get(lcQuestion), Answer: get(lcAnswer), Decision: get(lcDecision),
	}
	var review []string
	rawDate, shownDate := r.cellDate(row, rowNo, lay.col(lcDate))
	if t, ok := parseLegacyDate(rawDate); ok {
		q.Date = t
	} else {
		review = append(review, fmt.Sprintf("Не распознана дата «%s»", shownDate))
	}
	rawAns, shownAns := r.cellDate(row, rowNo, lay.col(lcAnswerDate))
	if t, ok := parseLegacyDate(rawAns); ok {
		q.AnswerDate = t
	} else {
		review = append(review, fmt.Sprintf("Не распознана дата получения ответа «%s»", shownAns))
	}

	hasText := q.Text != "" || q.Answer != "" || q.Decision != ""
	ownMeta := q.Responsible != "" || q.Ref != "" || q.Basis != "" || q.Date != nil || q.AnswerDate != nil || rawDate != "" || rawAns != ""

	if !hasText && !ownMeta {
		if numStr != "" {
			r.sh.SkippedTemplateRows++ // «пустая шаблонная строка» — заполнен только №
		} else {
			r.dis = append(r.dis, Disputed{r.name, rowNo, "Нет данных в распознанных колонках"})
		}
		return
	}

	// Строка без № и без собственных Ответственный/Дата/Раздел — продолжение предыдущей записи.
	if numStr == "" && !ownMeta && r.last != nil {
		r.last.Text = appendText(r.last.Text, q.Text)
		r.last.Answer = appendText(r.last.Answer, q.Answer)
		r.last.Decision = appendText(r.last.Decision, q.Decision)
		r.attachImages(r.last, rowNo)
		r.last.NeedsReview = joinReview(r.last.NeedsReview, fmt.Sprintf("Строка-продолжение R%d присоединена", rowNo))
		r.sh.ContinuationRows++
		return
	}
	if numStr == "" {
		review = append(review, reviewNoNumber)
	}
	q.NeedsReview = strings.Join(review, "; ")
	r.attachImages(q, rowNo)
	r.recs = append(r.recs, q)
	r.last = q
}

// attachImages раскладывает картинки строки: колонка вопроса — вопросу, колонка ответа — ответу.
func (r *qaReader) attachImages(q *LegacyQuestion, rowNo int) {
	qCol, aCol := r.lay.col(lcQuestion), r.lay.col(lcAnswer)
	for _, img := range r.pics[rowNo] {
		switch img.Col {
		case qCol:
			q.QuestionImages = append(q.QuestionImages, img)
		case aCol:
			q.AnswerImages = append(q.AnswerImages, img)
		}
	}
}

// finalize присваивает ключи и хэши, отсеивает записи без текста и дубли, собирает спорные строки.
func (r *qaReader) finalize(res *LegacyResult) {
	used := map[string]bool{}
	for _, q := range r.recs {
		if strings.TrimSpace(q.Text) == "" {
			r.dis = append(r.dis, Disputed{r.name, q.Row, "Нет текста вопроса — запись не перенесена"})
			continue
		}
		q.Acknowledged = strings.HasPrefix(qamatch.Normalize(q.Decision), acknowledgedRU)
		q.Key = fmt.Sprintf("%s|%d|%s", q.Sheet, q.GroupIndex, q.Number)
		if q.Number == "" || used[q.Key] {
			if q.Number != "" {
				q.NeedsReview = joinReview(q.NeedsReview, fmt.Sprintf("Повтор номера %s в группе", q.Number))
			}
			q.Key = fmt.Sprintf("%s|%s", q.Sheet, textKeyPart(q.Text))
		}
		if used[q.Key] {
			r.dis = append(r.dis, Disputed{r.name, q.Row, "Дубль текста вопроса без номера — запись не перенесена"})
			continue
		}
		used[q.Key] = true
		q.Hash = hashFields(q.Text, q.Answer, q.Decision, q.Responsible, dateISO(q.Date), dateISO(q.AnswerDate), q.Ref, q.Basis)
		if q.NeedsReview != "" {
			r.dis = append(r.dis, Disputed{r.name, q.Row, q.NeedsReview})
		}
		if q.Answer != "" {
			r.sh.Answers++
		}
		r.sh.Questions++
		res.Questions = append(res.Questions, *q)
	}
	res.Disputed = append(res.Disputed, r.dis...)
}
