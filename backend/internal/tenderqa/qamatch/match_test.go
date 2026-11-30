package qamatch

import (
	"reflect"
	"testing"
)

func intp(n int) *int { return &n }

// Общий набор данных: пакет 1 (2 строки), пакет 2 (1 строка), 4 вопроса.
func fixtures() ([]PackageItem, []Question) {
	items := []PackageItem{
		{ItemID: "i1", PackageID: "p1", PackageNumber: 1, FormNo: 1, ExternalID: "TH-AAAAAAAA", QuestionID: "q1",
			TextSnapshot: "Просим предоставить разрешение на строительство объекта"},
		{ItemID: "i2", PackageID: "p1", PackageNumber: 1, FormNo: 2, ExternalID: "TH-BBBBBBBB", QuestionID: "q2",
			TextSnapshot: "Просим уточнить, требуется ли геотехнический мониторинг и в чьей зоне ответственности"},
		{ItemID: "i3", PackageID: "p2", PackageNumber: 2, FormNo: 1, ExternalID: "TH-CCCCCCCC", QuestionID: "q3",
			TextSnapshot: "Просим подтвердить применение резьбовых муфт при армировании монолитных конструкций"},
	}
	questions := []Question{
		{ID: "q1", Seq: 1, Text: items[0].TextSnapshot, Ref: "Разрешение", Direction: "outgoing", Status: "sent"},
		{ID: "q2", Seq: 2, Text: items[1].TextSnapshot, Ref: "Мониторинг", Direction: "outgoing", Status: "sent"},
		{ID: "q3", Seq: 3, Text: items[2].TextSnapshot, Ref: "Монолит", Direction: "outgoing", Status: "sent"},
		{ID: "q4", Seq: 4, Text: "Просим подтвердить применение резьбовых муфт при армировании монолитных плит перекрытия", Ref: "Монолит", Direction: "outgoing", Status: "draft"},
		{ID: "q5", Seq: 5, Text: "Просим предоставить разрешение на строительство объекта", Ref: "", Direction: "incoming", Status: "draft"},
	}
	return items, questions
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"  Ёлка,   ЁЖИК!! №5 ": "елка ежик 5",
		"Hello-World  42":      "hello world 42",
		"":                     "",
		"...":                  "",
		"Пункт 5.2.1.1 (ПД)":   "пункт 5 2 1 1 пд",
		"а\tб\nв":              "а б в",
		"Разрешение на​":       "разрешение на",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTextHashIgnoresFormatting(t *testing.T) {
	a := TextHash("Планируемый срок — Январь 2027, ёлка")
	b := TextHash("планируемый   срок январь 2027 елка!")
	if a != b || len(a) != 64 {
		t.Fatalf("хэши должны совпадать и быть sha256 hex: %q vs %q", a, b)
	}
	if a == TextHash("другой текст") {
		t.Fatal("разные тексты — разные хэши")
	}
}

func TestSimilarity(t *testing.T) {
	if got := Similarity("", ""); got != 0 {
		t.Errorf("пустые → 0, got %v", got)
	}
	if got := Similarity("да", "да"); got != 1 {
		t.Errorf("одинаковые короткие → 1, got %v", got)
	}
	if got := Similarity("да", "ну"); got != 0 {
		t.Errorf("слова короче 3 букв не участвуют → 0, got %v", got)
	}
	// {просим, предоставить, разрешение, строительство} vs {просим, предоставить, заключение, мгэ}
	got := Similarity("Просим предоставить разрешение на строительство", "Просим предоставить заключение МГЭ")
	if got < 0.3 || got > 0.4 { // 2 / (4+3-2)... слова: просим, предоставить, разрешение, строительство | просим, предоставить, заключение, мгэ
		t.Errorf("Jaccard = %v, ожидалось ≈ 1/3", got)
	}
	if Similarity("Разрешение на строительство", "разрешение, на строительство!") != 1 {
		t.Error("регистр и пунктуация не должны влиять")
	}
}

func TestEmptyAnswer(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{ExternalID: "TH-AAAAAAAA", Answer: "  \n "}, "p1", items, qs, nil)
	if res.Result != ResultEmpty || res.Reason != "Пустой ответ — вопрос остаётся открытым" {
		t.Fatalf("got %+v", res)
	}
	if len(res.ProposedQuestionIDs) != 0 {
		t.Error("empty не предлагает вопросов")
	}
}

func TestMatchByID(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{ExternalID: "TH-BBBBBBBB", Answer: "Требуется, в зоне Заказчика"}, "", items, qs, nil)
	if res.Result != ResultExact || res.Reason != "Совпал ID строки" ||
		!reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q2"}) || res.PackageID != "p1" {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByIDWithSimilarText(t *testing.T) {
	items, qs := fixtures()
	row := ImportRow{ExternalID: "TH-AAAAAAAA", QuestionText: "Просим предоставить разрешение на строительство", Answer: "не получено"}
	if res := Match(row, "p1", items, qs, nil); res.Result != ResultExact {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByIDTextDiffers(t *testing.T) {
	items, qs := fixtures()
	row := ImportRow{ExternalID: "TH-AAAAAAAA", QuestionText: "Совершенно другой вопрос про фасады и остекление", Answer: "ответ"}
	res := Match(row, "p1", items, qs, nil)
	if res.Result != ResultReview || res.Reason != "ID совпал, текст вопроса отличается" ||
		!reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q1"}) {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByIDOtherTender(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{ExternalID: "TH-ZZZZZZZZ", FormNo: intp(1), QuestionText: "Просим предоставить разрешение на строительство объекта", Answer: "ответ"}, "p1", items, qs, nil)
	if res.Result != ResultError || res.Reason != "ID строки не найден в этом тендере" || len(res.ProposedQuestionIDs) != 0 {
		t.Fatalf("ненайденный ID — сразу error, без шагов 2–3: %+v", res)
	}
}

func TestMatchByIDPrefersKnownPackage(t *testing.T) {
	items, qs := fixtures()
	// Тот же ID в двух пакетах (условно) — приоритет у выбранного.
	items = append(items, PackageItem{ItemID: "i9", PackageID: "p3", PackageNumber: 3, FormNo: 1, ExternalID: "TH-AAAAAAAA", QuestionID: "q9"})
	res := Match(ImportRow{ExternalID: "TH-AAAAAAAA", Answer: "ответ"}, "p3", items, qs, nil)
	if !reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q9"}) {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByPackageAndFormNoWithText(t *testing.T) {
	items, qs := fixtures()
	row := ImportRow{FormNo: intp(2), QuestionText: items[1].TextSnapshot, Answer: "Требуется"}
	res := Match(row, "p1", items, qs, nil)
	if res.Result != ResultExact || res.Reason != "Пакет 1, № 2, текст совпал" || !reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q2"}) {
		t.Fatalf("got %+v", res)
	}

	row.QuestionText = "Просим уточнить по мониторингу"
	res = Match(row, "p1", items, qs, nil)
	if res.Result != ResultReview || res.Reason != "Пакет 1, № 2, текст отличается" {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByPackageAndFormNoWithoutText(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{FormNo: intp(1), Answer: "ответ"}, "p2", items, qs, nil)
	if res.Result != ResultReview || res.Reason != "Пакет 2, № 1 (текст вопроса в форме отсутствует)" ||
		!reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q3"}) {
		t.Fatalf("got %+v", res)
	}
}

func TestMatchByPackageAndFormNoMissing(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{FormNo: intp(7), Answer: "ответ"}, "p1", items, qs, nil)
	if res.Result != ResultError || res.Reason != "В пакете 1 нет вопроса № 7" {
		t.Fatalf("got %+v", res)
	}
}

func TestShuffledRowsDoNotMatter(t *testing.T) {
	items, qs := fixtures()
	// В ответной форме строки перемешаны и номера не совпадают с порядком — ID решает всё.
	rows := []ImportRow{
		{ExternalID: "TH-BBBBBBBB", FormNo: intp(1), Answer: "ответ на второй"},
		{ExternalID: "TH-AAAAAAAA", FormNo: intp(2), Answer: "ответ на первый"},
	}
	want := map[string]string{"TH-BBBBBBBB": "q2", "TH-AAAAAAAA": "q1"}
	for _, r := range rows {
		res := Match(r, "p1", items, qs, nil)
		if res.Result != ResultExact || res.ProposedQuestionIDs[0] != want[r.ExternalID] {
			t.Errorf("%s: %+v", r.ExternalID, res)
		}
	}
	// И порядок входных срезов не влияет.
	rev := []PackageItem{items[2], items[1], items[0]}
	revQ := []Question{qs[4], qs[3], qs[2], qs[1], qs[0]}
	a := Match(ImportRow{QuestionText: "Просим подтвердить применение резьбовых муфт при армировании", Answer: "да"}, "", items, qs, nil)
	b := Match(ImportRow{QuestionText: "Просим подтвердить применение резьбовых муфт при армировании", Answer: "да"}, "", rev, revQ, nil)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("результат зависит от порядка входа:\n%+v\n%+v", a, b)
	}
}

func TestMatchByTextSingleCandidate(t *testing.T) {
	items, qs := fixtures()
	row := ImportRow{QuestionText: "Просим предоставить разрешение на строительство", Answer: "не получено"}
	res := Match(row, "", items, qs, nil)
	if res.Result != ResultReview || res.Reason != "Совпадение по тексту, нужен выбор" {
		t.Fatalf("got %+v", res)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].QuestionID != "q1" || !reflect.DeepEqual(res.ProposedQuestionIDs, []string{"q1"}) {
		t.Fatalf("incoming q5 не должен предлагаться: %+v", res)
	}
}

func TestMatchByTextSeveralSimilar(t *testing.T) {
	items, qs := fixtures()
	row := ImportRow{QuestionText: "Просим подтвердить применение резьбовых муфт при армировании монолитных конструкций", Ref: "Монолит", Answer: "да"}
	res := Match(row, "", items, qs, nil)
	if res.Result != ResultReview || len(res.Candidates) != 2 {
		t.Fatalf("got %+v", res)
	}
	if res.Candidates[0].QuestionID != "q3" || res.Candidates[1].QuestionID != "q4" ||
		res.Candidates[0].Score < res.Candidates[1].Score {
		t.Errorf("кандидаты должны идти по убыванию балла: %+v", res.Candidates)
	}
	if res.ProposedQuestionIDs[0] != "q3" {
		t.Errorf("proposed = лучший: %+v", res.ProposedQuestionIDs)
	}
	if res.Candidates[0].Score > 1 {
		t.Errorf("балл не больше 1: %v", res.Candidates[0].Score)
	}
}

func TestMatchByTextRefBonus(t *testing.T) {
	_, qs := fixtures()
	// Сходство ≈0.43 с q3 — ниже порога без бонуса, выше — с бонусом при совпадении ref.
	text := "Просим подтвердить применение муфт"
	base := Similarity(text, qs[2].Text)
	if base >= 0.5 || base+refBonus < 0.5 {
		t.Fatalf("фикстура не годится для проверки бонуса: %v", base)
	}
	res := Match(ImportRow{QuestionText: text, Answer: "да"}, "", nil, qs, nil)
	if res.Result != ResultError {
		t.Fatalf("без ref кандидатов быть не должно: %+v", res)
	}
	res = Match(ImportRow{QuestionText: text, Ref: "монолит", Answer: "да"}, "", nil, qs, nil)
	if res.Result != ResultReview {
		t.Fatalf("с бонусом за ref ожидался review: %+v (base %v)", res, base)
	}
}

func TestMatchByTextNotFound(t *testing.T) {
	items, qs := fixtures()
	res := Match(ImportRow{QuestionText: "Что-то совсем иное про вентиляцию", Answer: "да"}, "", items, qs, nil)
	if res.Result != ResultError || res.Reason != "Не найден вопрос" {
		t.Fatalf("got %+v", res)
	}
	res = Match(ImportRow{Answer: "да"}, "", items, qs, nil)
	if res.Result != ResultError {
		t.Fatalf("без текста и номера — error: %+v", res)
	}
}

func TestIncomingNeverProposed(t *testing.T) {
	items, qs := fixtures()
	// Текст совпадает только с incoming-вопросом q5 и с outgoing q1; q5 в кандидаты не попадает.
	res := Match(ImportRow{QuestionText: qs[4].Text, Answer: "да"}, "", items, qs[3:], nil)
	for _, c := range res.Candidates {
		if c.QuestionID == "q5" {
			t.Fatalf("incoming предложен: %+v", res)
		}
	}
	if res.Result != ResultError {
		t.Fatalf("только incoming → error: %+v", res)
	}
}

func TestDuplicate(t *testing.T) {
	items, qs := fixtures()
	answers := []ConfirmedAnswer{{QuestionID: "q1", TextHash: TextHash("Не получено, планируемый срок сентябрь 2027")}}
	row := ImportRow{ExternalID: "TH-AAAAAAAA", Answer: "не получено; планируемый срок — сентябрь 2027"}
	res := Match(row, "p1", items, qs, answers)
	if res.Result != ResultDuplicate || res.Reason != "Такой ответ уже сохранён" {
		t.Fatalf("got %+v", res)
	}
	// Другой текст ответа → не дубль (уточнение).
	row.Answer = "Получено, срок изменён"
	if res := Match(row, "p1", items, qs, answers); res.Result != ResultExact {
		t.Fatalf("got %+v", res)
	}
	// Дубль по тексту (шаг 3).
	row = ImportRow{QuestionText: "Просим предоставить разрешение на строительство", Answer: "Не получено, планируемый срок сентябрь 2027"}
	if res := Match(row, "", items, qs, answers); res.Result != ResultDuplicate {
		t.Fatalf("got %+v", res)
	}
}

func TestEmptyBeatsEverything(t *testing.T) {
	items, qs := fixtures()
	answers := []ConfirmedAnswer{{QuestionID: "q1", TextHash: TextHash("")}}
	res := Match(ImportRow{ExternalID: "TH-AAAAAAAA", Answer: ""}, "p1", items, qs, answers)
	if res.Result != ResultEmpty {
		t.Fatalf("got %+v", res)
	}
}

func TestPunctuationOnlyAnswerIsNotEmpty(t *testing.T) {
	items, qs := fixtures()
	// «+» или «—» заказчик может писать как согласие — это не пустой ответ.
	if res := Match(ImportRow{ExternalID: "TH-AAAAAAAA", Answer: " + "}, "p1", items, qs, nil); res.Result != ResultExact {
		t.Fatalf("got %+v", res)
	}
}
