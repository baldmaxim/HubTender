package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
)

func (f *qaFixture) postEmail(number string, body map[string]any) (services.QAImportEmailResponse, int) {
	f.t.Helper()
	resp := f.do(f.coord, http.MethodPost, f.base(number)+"/imports/email", body)
	if resp.Code != http.StatusCreated && resp.Code != http.StatusOK {
		f.t.Fatalf("письмо: %d %s", resp.Code, resp.Body.String())
	}
	var out services.QAImportEmailResponse
	resp.data(f.t, &out)
	return out, resp.Code
}

func TestTenderQAIntegration_ImportEmailClarificationAndTwoSources(t *testing.T) {
	f := newQAFixture(t)
	qtext := "Каков класс бетона фундаментной плиты"
	q := f.readyQuestion(f.number, qtext, nil)
	pkg := f.mustPackage(f.number, []string{q.ID}, false, false)
	f.sendPackage(f.number, pkg).want(t, http.StatusOK)
	fq := f.readyQuestion(f.otherNum, "Вопрос чужого тендера", nil)
	fpkg := f.mustPackage(f.otherNum, []string{fq.ID}, false, false)

	// Письмо без нумерации цитирует вопрос: поиск по тексту даёт review с кандидатом; ручная привязка → confirm.
	mail1, code := f.postEmail(f.number, map[string]any{
		"from": "Заказчик <z@example.test>", "subject": "Re: вопросы", "email_date": "2026-11-21T10:00:00+03:00",
		"link": "https://mail.example.test/1", "text": qtext + "? Ответ: B30.",
	})
	if code != http.StatusCreated || mail1.Duplicate || len(mail1.Rows) != 1 {
		t.Fatalf("письмо 1: %d %+v", code, mail1.Duplicate)
	}
	r1 := mail1.Rows[0]
	if *r1.MatchResult != "review" || r1.BindingConfirmed || len(r1.Candidates) == 0 || r1.Candidates[0].QuestionID != q.ID ||
		r1.Candidates[0].Seq != q.Seq || !strings.HasPrefix(r1.Candidates[0].Text, "Каков класс") || r1.Locator != "frag:1" {
		t.Fatalf("строка письма: %+v", r1)
	}
	if mail1.Source.EmailText == nil || mail1.Source.EmailLink == nil {
		t.Errorf("источник письма неполный")
	}
	dupMail, code := f.postEmail(f.number, map[string]any{
		"from": "заказчик <z@example.test>", "email_date": "2026-11-21T10:00:00+03:00", "text": qtext + "?   ответ: b30.",
	})
	if code != http.StatusOK || !dupMail.Duplicate || dupMail.Source.ID != mail1.Source.ID {
		t.Fatalf("повтор письма: %d dup=%v", code, dupMail.Duplicate)
	}
	rowURL := func(sid, rid string) string { return f.base(f.number) + "/imports/" + sid + "/rows/" + rid }
	f.do(f.coord, http.MethodPatch, rowURL(mail1.Source.ID, r1.ID), map[string]any{"question_ids": []string{q.ID}}).want(t, http.StatusOK)
	res := f.confirm(mail1.Source.ID, mail1.Rows, f.number)
	if res.Created != 1 || res.Versions != 0 {
		t.Fatalf("confirm 1: %+v", res)
	}

	// Уточнённый ответ другого текста: версия 2, supersedes — первый ответ.
	mail2, _ := f.postEmail(f.number, map[string]any{
		"from": "z@example.test", "email_date": "2026-11-25", "text": "Уточняем: класс бетона плиты — B35, а не B30.",
	})
	if len(mail2.Rows) != 1 || *mail2.Rows[0].MatchResult != "error" {
		t.Fatalf("письмо 2: %+v", mail2.Rows)
	}
	f.do(f.coord, http.MethodPatch, rowURL(mail2.Source.ID, mail2.Rows[0].ID), map[string]any{"question_ids": []string{q.ID}}).want(t, http.StatusOK)
	res = f.confirm(mail2.Source.ID, mail2.Rows, f.number)
	if res.Created != 1 || res.Versions != 1 {
		t.Fatalf("confirm 2: %+v", res)
	}
	var card repository.QAQuestionCard
	resp := f.do(f.coord, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil)
	resp.data(t, &card)
	if len(card.Answers) != 2 || card.Answers[0].VersionNo != 1 || card.Answers[1].VersionNo != 2 ||
		card.Answers[1].SupersedesAnswer == nil || *card.Answers[1].SupersedesAnswer != card.Answers[0].ID ||
		card.LastAnswer == nil || card.LastAnswer.VersionNo != 2 || card.Status != "answered" {
		t.Fatalf("версии ответа: %+v", card.Answers)
	}
	if card.Answers[1].AnswerDate == nil || *card.Answers[1].AnswerDate != "2026-11-25" ||
		card.Answers[0].AnswerDate == nil || *card.Answers[0].AnswerDate != "2026-11-21" ||
		card.Answers[1].Sources[0].Kind != "email" || card.Answers[1].Sources[0].Fragment == nil {
		t.Fatalf("даты/источник: %+v", card.Answers[1])
	}
	// Даты в карточке и в строке списка: отправка пакета и дата последнего ответа.
	if card.SentDate == nil || *card.SentDate != "2026-11-20" || card.AnswerDate == nil || *card.AnswerDate != "2026-11-25" ||
		card.LastAnswer.AnswerDate == nil || *card.LastAnswer.AnswerDate != "2026-11-25" || card.LastAnswer.ReceivedAt == nil ||
		len(card.Packages) != 1 || card.Packages[0].SentDate == nil || *card.Packages[0].SentDate != "2026-11-20" {
		t.Fatalf("даты карточки: sent=%v answer=%v last=%+v", card.SentDate, card.AnswerDate, card.LastAnswer)
	}
	var listed *repository.QAQuestionItem
	for _, it := range f.listQuestions(f.coord, f.number) {
		if it.ID == q.ID {
			it := it
			listed = &it
		}
	}
	if listed == nil || listed.SentDate == nil || *listed.SentDate != "2026-11-20" || listed.AnswerDate == nil || *listed.AnswerDate != "2026-11-25" ||
		len(listed.Packages) != 1 || listed.Packages[0].SentDate == nil || *listed.Packages[0].SentDate != "2026-11-20" {
		t.Fatalf("даты в списке: %+v", listed)
	}

	// Та же формулировка пришла в таблице Excel: результат duplicate, после привязки — один ответ с двумя источниками.
	form := f.packageFile(f.coord, f.number, pkg.ID).Body.Bytes()
	reply := qaReplyFile(t, form, []qaFormRow{{"1", "", qtext, "", "Уточняем: класс бетона плиты — B35, а не B30.", pkg.Items[0].ExternalID}}, "")
	resp = f.uploadXlsx(f.coord, f.number, "таблица.xlsx", reply)
	resp.want(t, http.StatusCreated)
	var up services.QAXlsxUpload
	resp.data(t, &up)
	parsed := f.parseDefault(f.number, up.Source.ID, up)
	if len(parsed.Rows) != 1 || *parsed.Rows[0].MatchResult != "duplicate" || parsed.Rows[0].BindingConfirmed {
		t.Fatalf("строка Excel: %+v", parsed.Rows)
	}
	if res = f.confirm(up.Source.ID, parsed.Rows, f.number); res.Created != 0 || res.Skipped != 1 {
		t.Fatalf("дубль без привязки не должен подтверждаться: %+v", res)
	}
	f.do(f.coord, http.MethodPatch, rowURL(up.Source.ID, parsed.Rows[0].ID), map[string]any{"question_ids": []string{q.ID}}).want(t, http.StatusOK)
	res = f.confirm(up.Source.ID, parsed.Rows, f.number)
	if res.Created != 0 || res.Merged != 1 || res.Versions != 0 || f.countAnswers(f.number) != 2 {
		t.Fatalf("слияние: %+v, ответов %d", res, f.countAnswers(f.number))
	}
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil)
	resp.data(t, &card)
	srcs := card.Answers[1].Sources
	if len(card.Answers) != 2 || len(srcs) != 2 || srcs[0].Kind == srcs[1].Kind {
		t.Fatalf("источников у ответа: %+v", srcs)
	}

	// Явное «тот же ответ, что…» (merge_into_answer_id) присоединяет источник без новой записи.
	mail3, _ := f.postEmail(f.number, map[string]any{"text": "Повторяем ответ другими словами: B35.", "from": "z@example.test"})
	f.do(f.coord, http.MethodPatch, rowURL(mail3.Source.ID, mail3.Rows[0].ID),
		map[string]any{"question_ids": []string{q.ID}, "merge_into_answer_id": card.Answers[1].ID}).want(t, http.StatusOK)
	f.do(f.coord, http.MethodPatch, rowURL(mail3.Source.ID, mail3.Rows[0].ID),
		map[string]any{"merge_into_answer_id": "00000000-0000-4000-8000-000000000009"}).want(t, http.StatusUnprocessableEntity)
	if res = f.confirm(mail3.Source.ID, mail3.Rows, f.number); res.Merged != 1 || f.countAnswers(f.number) != 2 {
		t.Fatalf("merge_into: %+v", res)
	}

	// Письмо с нумерацией и ID чужого пакета: ID игнорируется с пояснением, номера идут в form_no.
	mail4, _ := f.postEmail(f.number, map[string]any{
		"text": "Добрый день, отвечаем по вашим вопросам в рамках тендера.\n" + fpkg.PublicID + "\n1. Принято, класс B40.\n2) Второй ответ.",
	})
	if !strings.Contains(mail4.PackageNote, fpkg.PublicID) || len(mail4.Rows) != 3 {
		t.Fatalf("письмо 4: note=%q строк=%d", mail4.PackageNote, len(mail4.Rows))
	}
	if mail4.Rows[1].FormNo == nil || *mail4.Rows[1].FormNo != 1 || mail4.Source.PackageID != nil {
		t.Fatalf("фрагменты письма: %+v", mail4.Rows[1])
	}
	// С явным пакетом нумерация сопоставляется по номеру в пакете.
	mail5, _ := f.postEmail(f.number, map[string]any{"text": "1. Принято, класс B40.", "package_id": pkg.ID})
	if *mail5.Rows[0].MatchResult != "review" || mail5.Rows[0].ProposedQuestionIDs[0] != q.ID || mail5.Rows[0].PackageNumber == nil {
		t.Fatalf("письмо 5: %+v", mail5.Rows[0])
	}
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/imports/email", map[string]any{"text": "x", "package_id": fpkg.ID}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/imports/email", map[string]any{"text": " "}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/imports/email", map[string]any{"text": "x", "link": "javascript:alert(1)"}).want(t, http.StatusUnprocessableEntity)
}

func TestTenderQAIntegration_ImportConfirmDoesNotDowngradeAnswered(t *testing.T) {
	f := newQAFixture(t)
	q := f.readyQuestion(f.number, "Какова глубина заложения фундамента", nil)
	pkg := f.mustPackage(f.number, []string{q.ID}, false, false)
	f.sendPackage(f.number, pkg).want(t, http.StatusOK)

	// Негодный package_id не оставляет источник без строк.
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/imports/email",
		map[string]any{"text": "1. Ответ", "package_id": "00000000-0000-4000-8000-000000000009"}).want(t, http.StatusUnprocessableEntity)
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_qa_sources WHERE tender_number = $1`, f.number)
	if n != 0 {
		t.Fatalf("источников после отказа: %d", n)
	}

	mail, _ := f.postEmail(f.number, map[string]any{"text": "1. Глубина 3,2 м, ответ полный.\n2. Частично: уточним позже."})
	if len(mail.Rows) != 2 {
		t.Fatalf("строк: %d", len(mail.Rows))
	}
	rowURL := func(rid string) string { return f.base(f.number) + "/imports/" + mail.Source.ID + "/rows/" + rid }
	f.do(f.coord, http.MethodPatch, rowURL(mail.Rows[0].ID), map[string]any{"question_ids": []string{q.ID}, "answer_kind": "full"}).want(t, http.StatusOK)
	f.do(f.coord, http.MethodPatch, rowURL(mail.Rows[1].ID), map[string]any{"question_ids": []string{q.ID}, "answer_kind": "partial"}).want(t, http.StatusOK)
	if res := f.confirm(mail.Source.ID, mail.Rows, f.number); res.Created != 2 || res.Versions != 1 {
		t.Fatalf("confirm: %+v", res)
	}
	if st := f.questionStatus(f.number, q.ID); st != "answered" {
		t.Fatalf("статус после full и partial в одном confirm: %s", st)
	}
}

// Ответ пришёл — вопрос был задан: подтверждение импорта двигает и draft, и review (раньше они оставались «Без ответа»).
func TestTenderQAIntegration_ImportConfirmAdvancesDraftAndReview(t *testing.T) {
	f := newQAFixture(t)
	cases := []struct{ name, status, kind, want string }{
		{"draft+full", "draft", "full", "answered"},
		{"review+full", "review", "full", "answered"},
		{"review+partial", "review", "partial", "partial"},
		{"draft+partial", "draft", "partial", "partial"},
	}
	for _, c := range cases {
		q := f.createQuestion(f.alice, f.number, "Вопрос "+c.name, nil)
		f.exec(`UPDATE public.tender_qa_questions SET status = $2 WHERE id = $1::uuid`, q.ID, c.status)
		mail, _ := f.postEmail(f.number, map[string]any{"text": "1. Ответ по вопросу " + c.name})
		if len(mail.Rows) != 1 {
			t.Fatalf("%s: строк %d", c.name, len(mail.Rows))
		}
		f.do(f.coord, http.MethodPatch, f.base(f.number)+"/imports/"+mail.Source.ID+"/rows/"+mail.Rows[0].ID,
			map[string]any{"question_ids": []string{q.ID}, "answer_kind": c.kind}).want(t, http.StatusOK)
		if res := f.confirm(mail.Source.ID, mail.Rows, f.number); res.Created != 1 {
			t.Fatalf("%s: confirm %+v", c.name, res)
		}
		if got := f.questionStatus(f.number, q.ID); got != c.want {
			t.Fatalf("%s: статус %s, ожидался %s", c.name, got, c.want)
		}
	}
}
