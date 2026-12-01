package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestTenderQAIntegration_ManualAnswer(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Какая марка бетона плиты?", nil) // draft: ответ пришёл — вопрос был задан
	path := f.base(f.number) + "/questions/" + q.ID + "/answers"

	// Ответ вносит только координатор; участник и не участник — 403, ответ не создаётся.
	f.do(f.nobody, http.MethodPost, path, map[string]any{"text": "x"}).want(t, http.StatusForbidden)
	f.do(f.bob, http.MethodPost, path, map[string]any{"text": "x"}).want(t, http.StatusForbidden)
	f.do(f.alice, http.MethodPost, path, map[string]any{"text": "x"}).want(t, http.StatusForbidden)
	if n := f.countAnswers(f.number); n != 0 {
		t.Fatalf("участник создал ответ: %d", n)
	}
	resp := f.do(f.coord, http.MethodPost, path, map[string]any{"text": "  B30 W8 F150  "})
	resp.want(t, http.StatusCreated)
	var a repository.QAAnswer
	resp.data(t, &a)
	if a.ID == "" || a.Text != "B30 W8 F150" || a.Kind != "full" || a.VersionNo != 1 || a.SupersedesAnswer != nil ||
		a.AnswerDate == nil || a.ReceivedAt == nil || a.ConfirmedBy == nil || a.ConfirmedByName == nil ||
		len(a.Sources) != 0 || len(a.Attachments) != 0 {
		t.Fatalf("ответ: %+v", a)
	}

	var card repository.QAQuestionCard
	f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil).data(t, &card)
	if card.Status != "answered" || card.RowVersion <= q.RowVersion || len(card.Answers) != 1 || card.Answers[0].ID != a.ID ||
		card.LastAnswer == nil {
		t.Fatalf("карточка после ответа: status=%s rv=%d answers=%d", card.Status, card.RowVersion, len(card.Answers))
	}
	audited := false
	for _, e := range card.Audit {
		audited = audited || e.Action == "answer.manual"
	}
	if !audited {
		t.Fatal("нет записи журнала answer.manual")
	}

	// К ответу файл добавляет только координатор (участнику — 403); в карточке он у ответа.
	f.upload(f.bob, f.number, "answer", a.ID, "письмо.txt", []byte("текст"), false).want(t, http.StatusForbidden)
	f.upload(f.coord, f.number, "answer", a.ID, "письмо.txt", []byte("текст"), false).want(t, http.StatusCreated)
	f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil).data(t, &card)
	if len(card.Answers[0].Attachments) != 1 {
		t.Fatalf("вложений у ответа: %d", len(card.Answers[0].Attachments))
	}

	// Второй ответ — версия 2, supersedes; статус остаётся answered, row_version растёт.
	rv := card.RowVersion
	resp = f.do(f.coord, http.MethodPost, path, map[string]any{"text": "Уточнение: B35"})
	resp.want(t, http.StatusCreated)
	var a2 repository.QAAnswer
	resp.data(t, &a2)
	if a2.VersionNo != 2 || a2.SupersedesAnswer == nil || *a2.SupersedesAnswer != a.ID {
		t.Fatalf("второй ответ: %+v", a2)
	}
	f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil).data(t, &card)
	if card.Status != "answered" || card.RowVersion <= rv || len(card.Answers) != 2 {
		t.Fatalf("после второго ответа: status=%s rv=%d answers=%d", card.Status, card.RowVersion, len(card.Answers))
	}

	// Пустой, пробельный, отсутствующий и слишком длинный текст — 422.
	for _, body := range []map[string]any{{"text": ""}, {"text": "   \n "}, {}, {"text": strings.Repeat("я", 32001)}} {
		f.do(f.coord, http.MethodPost, path, body).want(t, http.StatusUnprocessableEntity)
	}
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/00000000-0000-4000-8000-0000000000aa/answers",
		map[string]any{"text": "x"}).want(t, http.StatusNotFound)
	f.do(f.coord, http.MethodPost, f.base(f.otherNum)+"/questions/"+q.ID+"/answers",
		map[string]any{"text": "x"}).want(t, http.StatusNotFound)
}

func TestTenderQAIntegration_ManualAnswerStatuses(t *testing.T) {
	f := newQAFixture(t)
	for _, st := range []string{"review", "ready", "sent", "partial"} {
		q := f.createQuestion(f.alice, f.number, "Вопрос "+st, nil)
		f.exec(`UPDATE public.tender_qa_questions SET status = $2 WHERE id = $1::uuid`, q.ID, st)
		f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/"+q.ID+"/answers", map[string]any{"text": "Ответ"}).
			want(t, http.StatusCreated)
		if got := f.questionStatus(f.number, q.ID); got != "answered" {
			t.Fatalf("%s → %s, ожидался answered", st, got)
		}
	}
	for _, st := range []string{"closed", "withdrawn"} {
		q := f.createQuestion(f.alice, f.number, "Вопрос "+st, nil)
		f.exec(`UPDATE public.tender_qa_questions SET status = $2 WHERE id = $1::uuid`, q.ID, st)
		f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/"+q.ID+"/answers", map[string]any{"text": "Ответ"}).
			want(t, http.StatusUnprocessableEntity)
		if got := f.questionStatus(f.number, q.ID); got != st {
			t.Fatalf("%s изменился на %s", st, got)
		}
	}
	// Вопрос заказчика ответа заказчика не получает.
	in := f.createQuestion(f.alice, f.number, "Вопрос заказчика", map[string]any{"direction": "incoming"})
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/"+in.ID+"/answers", map[string]any{"text": "Ответ"}).
		want(t, http.StatusUnprocessableEntity)
	if n := f.countAnswers(f.number); n != 4 {
		t.Fatalf("ответов в тендере: %d, ожидалось 4", n)
	}
}
