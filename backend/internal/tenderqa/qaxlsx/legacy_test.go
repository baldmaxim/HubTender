package qaxlsx

import (
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func sheetByName(t *testing.T, res *LegacyResult, name string) LegacySheet {
	t.Helper()
	for _, s := range res.Sheets {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("лист %q не найден", name)
	return LegacySheet{}
}

func questionsOf(res *LegacyResult, sheet string) []LegacyQuestion {
	var out []LegacyQuestion
	for _, q := range res.Questions {
		if q.Sheet == sheet {
			out = append(out, q)
		}
	}
	return out
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestParseLegacyDates(t *testing.T) {
	cases := []struct {
		in   string
		want *time.Time
		ok   bool
	}{
		{"46344", ptr(date(2026, 11, 18)), true},
		{"46345.0", ptr(date(2026, 11, 19)), true},
		{"19.11.2026", ptr(date(2026, 11, 19)), true},
		{"Направлено 19.11.2026", ptr(date(2026, 11, 19)), true},
		{"1.2.2027", ptr(date(2027, 2, 1)), true},
		{"", nil, true},
		{"32.13.2026", nil, false},
		{"завтра", nil, false},
	}
	for _, c := range cases {
		got, ok := parseLegacyDate(c.in)
		if ok != c.ok || (c.want == nil) != (got == nil) || (got != nil && !got.Equal(*c.want)) {
			t.Errorf("parseLegacyDate(%q) = %v, %v", c.in, got, ok)
		}
	}
}

func TestParseLegacySheetsOverview(t *testing.T) {
	res, err := ParseLegacy(legacyWorkbook(t, "A2"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		kind      string
		header    int
		direction string
		required  bool
	}{
		"Вопросы":              {SheetQA, 4, DirOutgoing, false},
		"Допвопросы":           {SheetQA, 4, DirIncoming, false},
		"Вопросы Заказчика":    {SheetQA, 1, DirIncoming, false},
		"ЭОМ, СС":              {SheetTZEdit, 1, "", false},
		"Общестрой":            {SheetCalcCheck, 1, "", false},
		"Несоответствия СТУТУ": {SheetSTU, 1, "", false},
		"Прочее":               {SheetUnknown, 0, "", false},
	}
	if len(res.Sheets) != len(want) {
		t.Fatalf("листов %d, ожидалось %d", len(res.Sheets), len(want))
	}
	for name, w := range want {
		s := sheetByName(t, res, name)
		if s.Kind != w.kind || s.HeaderRow != w.header || s.Direction != w.direction || s.DirectionRequired != w.required {
			t.Errorf("%s: %+v, ожидалось %+v", name, s, w)
		}
	}
}

func TestParseLegacyQASheet(t *testing.T) {
	res, err := ParseLegacy(legacyWorkbook(t, "A2"))
	if err != nil {
		t.Fatal(err)
	}
	s := sheetByName(t, res, "Вопросы")
	if len(s.Groups) != 2 || !s.Groups[0].Sent || s.Groups[0].Row != 7 || s.Groups[0].Index != 1 ||
		s.Groups[0].SentDate == nil || !s.Groups[0].SentDate.Equal(date(2026, 11, 19)) ||
		s.Groups[1].Sent || s.Groups[1].SentDate != nil || s.Groups[1].Row != 12 || s.Groups[1].Index != 2 {
		t.Fatalf("группы: %+v", s.Groups)
	}
	if s.Questions != 6 || s.Answers != 2 || s.SkippedTemplateRows != 1 || s.ContinuationRows != 1 {
		t.Errorf("счётчики: %+v", s)
	}

	qs := questionsOf(res, "Вопросы")
	if len(qs) != 6 {
		t.Fatalf("вопросов %d", len(qs))
	}
	q1, q2, q3, q4, qa, qb := qs[0], qs[1], qs[2], qs[3], qs[4], qs[5]

	if q1.Key != "Вопросы|1|1" || q1.GroupIndex != 1 || q1.Number != "1" || q1.Row != 8 || q1.Responsible != "Иванов А.А." ||
		q1.Ref != "Разрешение" || q1.Answer != "не получено" || !q1.Acknowledged || q1.Decision != "Принято к сведению" {
		t.Errorf("q1: %+v", q1)
	}
	if q1.Date == nil || !q1.Date.Equal(date(2026, 11, 18)) {
		t.Errorf("q1.Date (число с датным форматом): %v", q1.Date)
	}
	if q2.Date == nil || !q2.Date.Equal(date(2026, 11, 18)) || q2.AnswerDate == nil || !q2.AnswerDate.Equal(date(2026, 11, 20)) || q2.Acknowledged {
		t.Errorf("q2 даты: %v %v ack=%v", q2.Date, q2.AnswerDate, q2.Acknowledged)
	}
	if len(q2.AnswerImages) != 1 || len(q2.QuestionImages) != 0 || q2.AnswerImages[0].Cell != "G9" {
		t.Errorf("q2 картинки: %+v", q2)
	}
	// Продолжение дописано к вопросу 3.
	if q3.Text != "Вопрос три без ответа\n(продолжение вопроса три)" || !strings.Contains(q3.NeedsReview, "Строка-продолжение R11 присоединена") {
		t.Errorf("q3: %+v", q3)
	}
	// Вторая группа.
	if q4.Key != "Вопросы|2|4" || q4.GroupIndex != 2 || q4.NeedsReview != "" {
		t.Errorf("q4: %+v", q4)
	}
	// Строки без № со своим «Ответственный» — отдельные вопросы с ключом по тексту.
	for _, q := range []LegacyQuestion{qa, qb} {
		if q.Number != "" || q.GroupIndex != 2 || q.NeedsReview != "Нет номера в таблице" || q.Responsible != "Сидоров В.В." {
			t.Errorf("без номера: %+v", q)
		}
		if want := "Вопросы|" + textKeyPart(q.Text); q.Key != want {
			t.Errorf("ключ %q, want %q", q.Key, want)
		}
	}
	if qa.Key == qb.Key {
		t.Error("разные тексты — разные ключи")
	}
	if len(qa.QuestionImages) != 1 || qa.QuestionImages[0].Cell != "F14" || qa.Decision != "Вес учтён" {
		t.Errorf("qa: %+v", qa)
	}
	if qa.Date == nil || !qa.Date.Equal(date(2026, 11, 24)) {
		t.Errorf("qa.Date = %v", qa.Date)
	}

	// Спорные строки: продолжение и две строки без №.
	var disputed []int
	for _, d := range res.Disputed {
		if d.Sheet == "Вопросы" {
			disputed = append(disputed, d.Row)
		}
	}
	if len(disputed) != 3 {
		t.Errorf("спорных строк %v", disputed)
	}
}

func TestParseLegacyHashStability(t *testing.T) {
	a, _ := ParseLegacy(legacyWorkbook(t, "A2"))
	b, _ := ParseLegacy(legacyWorkbook(t, "A2"))
	c, _ := ParseLegacy(legacyWorkbook(t, "Другой ответ"))
	qa, qb, qc := questionsOf(a, "Вопросы"), questionsOf(b, "Вопросы"), questionsOf(c, "Вопросы")
	for i := range qa {
		if qa[i].Hash != qb[i].Hash || qa[i].Key != qb[i].Key || len(qa[i].Hash) != 64 {
			t.Errorf("повторный разбор дал другой ключ/хэш: %d", i)
		}
		changed := qa[i].Hash != qc[i].Hash
		if (i == 1) != changed {
			t.Errorf("вопрос %d: смена хэша = %v (должна быть только у вопроса 2)", i, changed)
		}
		if qa[i].Key != qc[i].Key {
			t.Errorf("ключ не должен зависеть от ответа: %q / %q", qa[i].Key, qc[i].Key)
		}
	}
}

func TestParseLegacyExtraQuestionsSheet(t *testing.T) {
	res, _ := ParseLegacy(legacyWorkbook(t, "A2"))
	s := sheetByName(t, res, "Допвопросы")
	if s.DirectionRequired || s.Direction != DirIncoming || s.Questions != 1 || s.SkippedTemplateRows != 1 {
		t.Errorf("Допвопросы: %+v", s)
	}
	q := questionsOf(res, "Допвопросы")[0]
	if q.Basis != "ТЗ п. 5" || q.Ref != "ЭОМ" || q.Key != "Допвопросы|0|1" || q.GroupIndex != 0 || q.Answer != "Ответ допа" {
		t.Errorf("вопрос допа: %+v", q)
	}
	inc := sheetByName(t, res, "Вопросы Заказчика")
	if inc.Direction != DirIncoming || inc.DirectionRequired || inc.Questions != 2 || inc.Answers != 1 {
		t.Errorf("incoming: %+v", inc)
	}
}

func TestParseLegacyClarifications(t *testing.T) {
	res, err := ParseLegacy(legacyWorkbook(t, "A2"))
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]LegacyClarification{}
	for _, c := range res.Clarifications {
		byKey[c.Key] = c
	}

	// tz_edit
	tz := sheetByName(t, res, "ЭОМ, СС")
	if tz.Clarifications != 4 || tz.SkippedTemplateRows != 1 {
		t.Errorf("tz_edit счётчики: %+v", tz)
	}
	c1 := byKey["ЭОМ, СС|1"]
	if c1.Kind != KindTZEdit || c1.Section != "ЭОМ, СС" || c1.Appendix != "ТЗ РД, п. 5.2.1.1" || c1.OriginalText != "Кабельными линиями" ||
		c1.ProposedText != "Изложить: шинопроводом" || c1.Rationale != "Согласно проекту ИОС1" || c1.Responsible != "Иванов И.И." ||
		c1.PricingNote != "Влияние: высокое" || c1.Legend != "есть в ТЗ, нет в ПД" || c1.NeedsReview != "" || len(c1.Hash) != 64 {
		t.Errorf("tz_edit №1: %+v", c1)
	}
	if c2 := byKey["ЭОМ, СС|2"]; c2.Appendix != "ТЗ РД, п. 5.2.1.9" || c2.OriginalText != "" {
		t.Errorf("tz_edit №2: %+v", c2)
	}
	var noNum, dup int
	for _, c := range res.Clarifications {
		if c.Sheet != "ЭОМ, СС" {
			continue
		}
		if c.Number == "" && c.NeedsReview == "Нет номера в таблице" && strings.HasPrefix(c.Key, "ЭОМ, СС|t:") {
			noNum++
		}
		if c.Number == "2" && strings.Contains(c.NeedsReview, "Повтор номера 2") && strings.HasPrefix(c.Key, "ЭОМ, СС|t:") {
			dup++
		}
	}
	if noNum != 1 || dup != 1 {
		t.Errorf("без номера: %d, повтор: %d", noNum, dup)
	}

	// calc_check
	cc := sheetByName(t, res, "Общестрой")
	if cc.Clarifications != 5 || cc.SkippedTemplateRows != 3 {
		t.Errorf("calc_check счётчики: %+v", cc)
	}
	wantStatus := map[string]string{
		"Общестрой|4": ExecDone, "Общестрой|5": ExecOpen, "Общестрой|6": ExecInProgress, "Общестрой|7": ExecNotNeeded, "Общестрой|8": ExecOpen,
	}
	for k, w := range wantStatus {
		if byKey[k].ExecStatus != w || byKey[k].Kind != KindCalcCheck || byKey[k].Section != "Общестрой" {
			t.Errorf("%s: %+v, ожидался статус %s", k, byKey[k], w)
		}
	}
	if c := byKey["Общестрой|4"]; c.RequiredText != "Учесть кабельную линию" || c.DocumentRef != "ПД п. 3" ||
		c.Responsible != "Петров П.П." || c.Note != "" {
		t.Errorf("calc_check №4: %+v", c)
	}

	// СТУ/ТУ
	stu := byKey["Несоответствия СТУТУ|1"]
	if stu.Kind != KindTZEdit || stu.Section != "Несоответствия СТУ/ТУ" || stu.OriginalText != "Требование Х" ||
		stu.Rationale != "Обоснование Х" || stu.Note != "Комментарий Х" || stu.Appendix != "ЭОМ" {
		t.Errorf("СТУ: %+v", stu)
	}
	if s := sheetByName(t, res, "Несоответствия СТУТУ"); s.Clarifications != 1 || s.SkippedTemplateRows != 1 {
		t.Errorf("СТУ счётчики: %+v", s)
	}
}

func TestExecStatusFromText(t *testing.T) {
	cases := map[string]string{
		"Выполнено": ExecDone, "учтено в расчёте": ExecDone, "В работе": ExecInProgress, "Не требуется": ExecNotNeeded,
		"не выполнено": ExecOpen, "Не учтено": ExecOpen, "": ExecOpen, "что-то": ExecOpen,
	}
	for in, want := range cases {
		if got := execStatusFromText(in); got != want {
			t.Errorf("%q → %s, want %s", in, got, want)
		}
	}
}

// Дубли ключей не должны попасть в БД: повтор № уходит на ключ по тексту, дубль текста без № — в спорные.
func TestParseLegacyKeyCollisions(t *testing.T) {
	f := excelize.NewFile()
	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 1, "№", "Ответственный", "Вопросы участника тендера", "Ответ Заказчика")
	setRow(t, f, sh, 2, "", "", "Направлено 01.12.2026")
	setRow(t, f, sh, 3, 1, "Иванов", "Первый", "Да")
	setRow(t, f, sh, 4, 1, "Петров", "Тоже номер 1", "Нет") // повтор №
	setRow(t, f, sh, 5, "", "Сидоров", "Без номера", "")
	setRow(t, f, sh, 6, "", "Сидоров", "без  НОМЕРА!", "") // тот же текст после нормализации
	setRow(t, f, sh, 7, 7, "Иванов", "", "Ответ без вопроса")
	res, err := ParseLegacy(mustWrite(t, f))
	if err != nil {
		t.Fatal(err)
	}
	qs := res.Questions
	if len(qs) != 3 {
		t.Fatalf("вопросов %d: %+v", len(qs), qs)
	}
	keys := map[string]bool{}
	for _, q := range qs {
		if keys[q.Key] {
			t.Errorf("ключ повторился: %q", q.Key)
		}
		keys[q.Key] = true
	}
	if qs[1].Number != "1" || !strings.Contains(qs[1].NeedsReview, "Повтор номера 1") || !strings.HasPrefix(qs[1].Key, "Вопросы|t:") {
		t.Errorf("повтор №: %+v", qs[1])
	}
	var reasons []string
	for _, d := range res.Disputed {
		reasons = append(reasons, d.Reason)
	}
	joined := strings.Join(reasons, " | ")
	if !strings.Contains(joined, "Дубль текста") || !strings.Contains(joined, "Нет текста вопроса") {
		t.Errorf("спорные: %s", joined)
	}
}

func TestParseLegacyContinuationDoesNotCrossGroups(t *testing.T) {
	f := excelize.NewFile()
	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 1, "№", "Вопросы участника тендера", "Ответ Заказчика")
	setRow(t, f, sh, 2, 1, "Направлено 01.12.2026")
	setRow(t, f, sh, 3, 1, "Вопрос 1", "Ответ 1")
	setRow(t, f, sh, 4, "", "", "продолжение ответа 1")
	setRow(t, f, sh, 5, 1, "Будет направлено")
	setRow(t, f, sh, 6, "", "Висящая строка")
	res, err := ParseLegacy(mustWrite(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Questions) != 2 {
		t.Fatalf("%+v", res.Questions)
	}
	if res.Questions[0].Answer != "Ответ 1\nпродолжение ответа 1" {
		t.Errorf("ответ: %q", res.Questions[0].Answer)
	}
	if res.Questions[1].NeedsReview != "Нет номера в таблице" || res.Questions[1].GroupIndex != 2 {
		t.Errorf("висящая строка не должна цепляться к чужой группе: %+v", res.Questions[1])
	}
}

// Пять листов calc_check, в которых заполнен только № (как в 347): записей нет, шаблонные строки посчитаны.
func TestParseLegacyFiveEmptyCalcCheckSheets(t *testing.T) {
	f := excelize.NewFile()
	names := []string{"Общестрой", "Фасад, остекление", "Отделка", "ЭОМ, СС", "ОВ, ВК"}
	for i, name := range names {
		if i == 0 {
			_ = f.SetSheetName("Sheet1", name)
		} else {
			mustSheet(t, f, name)
		}
		setRow(t, f, name, 1, "№ п/п", "Наименование работ (учесть/проверить)", "Обоснование (документ, пункт)", "Ответственный", "Статус выполнения")
		for r := 2; r <= 16; r++ {
			setRow(t, f, name, r, r-1)
		}
	}
	res, err := ParseLegacy(mustWrite(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sheets) != 5 || len(res.Clarifications) != 0 || len(res.Questions) != 0 || len(res.Disputed) != 0 {
		t.Fatalf("%+v", res)
	}
	for _, s := range res.Sheets {
		if s.Kind != SheetCalcCheck || s.HeaderRow != 1 || s.SkippedTemplateRows != 15 {
			t.Errorf("%+v", s)
		}
	}
}

func TestDetectDirectionExtraQuestions(t *testing.T) {
	cases := []struct {
		sheet, header string
		dir           string
		required      bool
	}{
		{"Доп вопросы", "Вопросы", DirIncoming, false},
		{"доп.вопросы", "Вопросы", DirIncoming, false},
		{"Доп-вопросы", "Вопросы", DirIncoming, false},
		{"ДОПВОПРОСЫ", "Вопросы участника тендера", DirIncoming, false},
		{"Лист1", "Вопросы других участников", DirIncoming, false},
		{"Вопросы других участников", "Вопросы", DirIncoming, false},
		{"Вопросы", "Вопросы участника тендера", DirOutgoing, false},
		{"Вопросы", "Вопросы Заказчика", DirIncoming, false},
		{"Лист1", "Вопрос", "", true},
	}
	for _, c := range cases {
		d, r := detectDirection(c.sheet, c.header)
		if d != c.dir || r != c.required {
			t.Errorf("%q/%q: %q %v, ожидалось %q %v", c.sheet, c.header, d, r, c.dir, c.required)
		}
	}
}
