package qaxlsx

import (
	"os"
	"path/filepath"
	"testing"
)

// Реальные образцы не лежат в репозитории: каталоги задаются переменными окружения.
//
//	QA_SAMPLES_DIR — корень репозитория (347-е файлы);
//	QA_TENDER_DIR  — каталог «.../ЭОМ/Объекты» с образцами 341 и 343.
func realSample(t *testing.T, envVar string, parts ...string) []byte {
	t.Helper()
	dir := os.Getenv(envVar)
	if dir == "" {
		t.Skipf("не задана переменная %s", envVar)
	}
	data, err := os.ReadFile(filepath.Join(append([]string{dir}, parts...)...))
	if err != nil {
		t.Skipf("образец недоступен: %v", err)
	}
	return data
}

func TestRealSample347QA(t *testing.T) {
	data := realSample(t, "QA_SAMPLES_DIR", "347. Лот 30 (ЛСР) Форма Вопрос-ответ.xlsx")
	res, err := ParseLegacy(data)
	if err != nil {
		t.Fatal(err)
	}
	s := sheetByName(t, res, "Вопросы")
	if s.Kind != SheetQA || s.HeaderRow != 4 || s.Direction != DirOutgoing || s.DirectionRequired {
		t.Fatalf("Вопросы: %+v", s)
	}
	if len(s.Groups) != 2 || !s.Groups[0].Sent || s.Groups[0].Row != 7 || s.Groups[0].SentDate == nil ||
		s.Groups[0].SentDate.Format("02.01.2006") != "19.11.2026" || s.Groups[1].Sent || s.Groups[1].Row != 34 {
		t.Fatalf("группы: %+v", s.Groups)
	}
	qs := questionsOf(res, "Вопросы")
	var g1, g2, numbered, unnumbered, withAnswer int
	for _, q := range qs {
		switch q.GroupIndex {
		case 1:
			g1++
		case 2:
			g2++
		}
		if q.Number == "" {
			unnumbered++
		} else {
			numbered++
		}
		if q.Answer != "" {
			withAnswer++
		}
	}
	t.Logf("347 Вопросы: всего %d, группа1=%d, группа2=%d, с №=%d, без №=%d, с ответом=%d, шаблонных=%d, продолжений=%d",
		len(qs), g1, g2, numbered, unnumbered, withAnswer, s.SkippedTemplateRows, s.ContinuationRows)
	if g1 != 26 || g2 != 3 || numbered != 27 || unnumbered != 2 || len(qs) != 29 {
		t.Errorf("ожидалось 26 + 3 (27 с № и 2 без №)")
	}
	// Строки 36 и 37 — без номера, со своим «Ответственный»; картинка F36 у вопроса строки 36.
	var q36, q37 *LegacyQuestion
	for i := range qs {
		switch qs[i].Row {
		case 36:
			q36 = &qs[i]
		case 37:
			q37 = &qs[i]
		}
	}
	if q36 == nil || q37 == nil || q36.NeedsReview != "Нет номера в таблице" || q37.NeedsReview != "Нет номера в таблице" {
		t.Fatalf("строки 36/37: %+v / %+v", q36, q37)
	}
	if len(q36.QuestionImages) != 1 || q36.QuestionImages[0].Cell != "F36" || q36.QuestionImages[0].Ext != "png" || len(q36.QuestionImages[0].Data) == 0 {
		t.Errorf("картинка F36: %+v", q36.QuestionImages)
	}
	if len(q37.QuestionImages) != 0 {
		t.Errorf("у строки 37 картинок нет: %+v", q37.QuestionImages)
	}
	// Даты: C25 = 46344 → 18.11.2026.
	for _, q := range qs {
		if q.Row == 25 && (q.Date == nil || q.Date.Format("02.01.2006") != "18.11.2026") {
			t.Errorf("дата строки 25: %v", q.Date)
		}
	}
	extra := sheetByName(t, res, "Допвопросы")
	if extra.Kind != SheetQA || extra.DirectionRequired || extra.Direction != DirIncoming || extra.Questions != 0 || extra.SkippedTemplateRows != 1 {
		t.Errorf("Допвопросы: %+v", extra)
	}
	// Ключи уникальны.
	seen := map[string]bool{}
	for _, q := range res.Questions {
		if seen[q.Key] {
			t.Errorf("повтор ключа %q", q.Key)
		}
		seen[q.Key] = true
	}
}

func TestRealSample347Clarifications(t *testing.T) {
	data := realSample(t, "QA_SAMPLES_DIR", "347. Лот 30 (ЛСР) Уточнение по ТЗ.xlsx")
	res, err := ParseLegacy(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sheets) != 5 || len(res.Clarifications) != 0 || len(res.Questions) != 0 {
		t.Fatalf("листов %d, уточнений %d, вопросов %d", len(res.Sheets), len(res.Clarifications), len(res.Questions))
	}
	for _, s := range res.Sheets {
		t.Logf("347 ТЗ «%s»: kind=%s header=%d шаблонных=%d", s.Name, s.Kind, s.HeaderRow, s.SkippedTemplateRows)
		if s.Kind != SheetCalcCheck || s.HeaderRow != 1 || s.SkippedTemplateRows != 15 {
			t.Errorf("%s: %+v", s.Name, s)
		}
	}
}

func TestRealSample343(t *testing.T) {
	data := realSample(t, "QA_TENDER_DIR", "343. БЦ Огни (Донстрой) ", "343. БЦ Огни (Донстрой) Уточнение по ТЗ.xlsx")
	res, err := ParseLegacy(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sheets) != 1 || res.Sheets[0].Kind != SheetTZEdit || res.Sheets[0].HeaderRow != 1 {
		t.Fatalf("листы: %+v", res.Sheets)
	}
	s := res.Sheets[0]
	t.Logf("343 «%s»: уточнений=%d, шаблонных=%d, спорных=%d", s.Name, s.Clarifications, s.SkippedTemplateRows, len(res.Disputed))
	if s.Clarifications != 193 || s.SkippedTemplateRows != 0 {
		t.Errorf("ожидалось 193 записи: %+v", s)
	}
	seen := map[string]bool{}
	for _, c := range res.Clarifications {
		if seen[c.Key] {
			t.Errorf("повтор ключа %q", c.Key)
		}
		seen[c.Key] = true
	}
	first := res.Clarifications[0]
	if first.Key != "ЭОМ, СС|1" || first.Appendix == "" || first.OriginalText == "" || first.ProposedText == "" ||
		first.Rationale == "" || first.PricingNote == "" || first.Legend == "" {
		t.Errorf("первая запись: %+v", first)
	}
}

func TestRealSample341(t *testing.T) {
	data := realSample(t, "QA_TENDER_DIR", "341. Капельский (СОЮЗ)", "341. Капельский (СОЮЗ) _ Вопрос-ответ.xlsx")
	res, err := ParseLegacy(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sheets) != 1 {
		t.Fatalf("листы: %+v", res.Sheets)
	}
	s := res.Sheets[0]
	t.Logf("341 «%s»: kind=%s header=%d direction_required=%v вопросов=%d ответов=%d групп=%d",
		s.Name, s.Kind, s.HeaderRow, s.DirectionRequired, s.Questions, s.Answers, len(s.Groups))
	if s.Kind != SheetQA || s.HeaderRow != 1 || !s.DirectionRequired || len(s.Groups) != 0 || s.Questions != 11 {
		t.Errorf("341: %+v", s)
	}
	for _, q := range res.Questions {
		if q.GroupIndex != 0 || q.Decision == "" || q.Answer != "" {
			t.Errorf("341 вопрос: %+v", q)
		}
	}
}

// Тот же файл как «ответная форма»: автоопределение шапки и картинка F36 в строке 36.
func TestRealSample347AsAnswerForm(t *testing.T) {
	data := realSample(t, "QA_SAMPLES_DIR", "347. Лот 30 (ЛСР) Форма Вопрос-ответ.xlsx")
	w, err := OpenWorkbook(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var prev SheetPreview
	for _, p := range w.SheetsPreview() {
		if p.Name == "Вопросы" {
			prev = p
		}
	}
	d := prev.Detected
	t.Logf("347 detected: header=%d columns=%v, строк предпросмотра=%d", d.HeaderRow, d.Columns, len(prev.Rows))
	if d.HeaderRow != 4 || d.Columns[ColFormNo] != 0 || d.Columns[ColRef] != 4 || d.Columns[ColQuestion] != 5 || d.Columns[ColAnswer] != 6 || d.Columns[ColExternalID] != -1 {
		t.Fatalf("detected: %+v", d)
	}
	rows, err := w.ReadAnswerRows("Вопросы", d.HeaderRow, d.Columns)
	if err != nil {
		t.Fatal(err)
	}
	var imgRows int
	for _, r := range rows {
		if len(r.Images) > 0 {
			imgRows++
			if r.RowNo != 36 || r.Images[0].Cell != "F36" {
				t.Errorf("картинка не в строке 36: %+v", r.Images[0].Cell)
			}
		}
	}
	// 26 + 3 вопроса + 2 групповые строки (A=1, текст в F) — групповые читаются как обычные строки формы.
	t.Logf("347 как ответная форма: строк=%d, строк с картинками=%d", len(rows), imgRows)
	if imgRows != 1 {
		t.Errorf("строк с картинками %d", imgRows)
	}
}
