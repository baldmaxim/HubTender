package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Привязка QA к номеру тендера без версии: переживает удаление версий расчёта,
// работает для записи перечня без расчёта, номер в пути декодируется и обрезается.

// registryRow заводит строку перечня с номером (как есть, без btrim) и чистит её с QA-данными.
func (f *qaFixture) registryRow(number, title string) string {
	f.t.Helper()
	var id string
	f.scan(&id, `INSERT INTO public.tender_registry (title, client_name, sort_order, tender_number)
		VALUES ($1, 'Заказчик перечня', (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM public.tender_registry), $2)
		RETURNING id::text`, title, number)
	f.cleanupQA(strings.TrimSpace(number))
	f.t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_registry WHERE id = $1::uuid`, id)
	})
	return id
}

func (f *qaFixture) anchor(user, regID string) qaResp {
	f.t.Helper()
	return f.do(user, http.MethodGet, "/api/v1/tender-registry/"+regID+"/qa-anchor", nil)
}

func (f *qaFixture) listQuestions(user, number string) []repository.QAQuestionItem {
	f.t.Helper()
	resp := f.do(user, http.MethodGet, f.base(number)+"/questions", nil)
	resp.want(f.t, http.StatusOK)
	var items []repository.QAQuestionItem
	resp.data(f.t, &items)
	return items
}

func TestTenderQAIntegration_SurvivesCalcVersionDelete(t *testing.T) {
	f := newQAFixture(t)
	q1 := f.createQuestion(f.alice, f.number, "Вопрос до удаления версий", nil)
	resp := f.do(f.alice, http.MethodPost, f.base(f.number)+"/clarifications",
		map[string]any{"kind": "tz_edit", "section": "АР"})
	resp.want(t, http.StatusCreated)

	var regID string
	f.scan(&regID, `SELECT id::text FROM public.tender_registry WHERE tender_number = $1`, f.number)
	var a repository.QAAnchor
	resp = f.anchor(f.bob, regID)
	resp.want(t, http.StatusOK)
	resp.data(t, &a)
	if a.TenderNumber != f.number || !a.HasCalcTender || a.CalcTenderID == nil || *a.CalcTenderID != f.v2 {
		t.Fatalf("якорь с двумя версиями (последняя v2): %+v", a)
	}

	// Удаляем v1: вопросы целы; открытие по номеру из якоря видит их.
	f.exec(`DELETE FROM public.tenders WHERE id = $1::uuid`, f.v1)
	if items := f.listQuestions(f.bob, a.TenderNumber); len(items) != 1 || items[0].ID != q1.ID {
		t.Fatalf("после удаления v1: %+v", items)
	}
	resp = f.anchor(f.bob, regID)
	resp.data(t, &a)
	if !a.HasCalcTender || a.CalcTenderID == nil || *a.CalcTenderID != f.v2 {
		t.Fatalf("якорь после удаления v1: %+v", a)
	}

	// Удаляем и v2: расчёта нет вообще — вопросы видны, новые создаются, позиции пусты.
	f.exec(`DELETE FROM public.tenders WHERE id = $1::uuid`, f.v2)
	resp = f.anchor(f.bob, regID)
	resp.want(t, http.StatusOK)
	var a2 repository.QAAnchor
	resp.data(t, &a2)
	if a2.HasCalcTender || a2.CalcTenderID != nil || a2.TenderNumber != f.number || a2.ClientName != "Заказчик QA" {
		t.Fatalf("якорь без расчёта: %+v", a2)
	}
	if items := f.listQuestions(f.alice, a2.TenderNumber); len(items) != 1 || items[0].ID != q1.ID {
		t.Fatalf("после удаления всех версий: %+v", items)
	}
	f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q1.ID, nil).want(t, http.StatusOK)
	q2 := f.createQuestion(f.bob, f.number, "Вопрос уже без расчёта", nil)
	if q2.Seq != 2 || q2.TenderNumber != f.number {
		t.Fatalf("seq продолжается: %+v", q2.QAQuestion)
	}
	var pos []repository.QAPosition
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/positions", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &pos)
	if len(pos) != 0 || !strings.Contains(resp.Body.String(), `"data":[]`) {
		t.Fatalf("позиции без расчёта: %s", resp.Body.String())
	}
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_qa_questions WHERE tender_number = $1`, f.number)
	if n != 2 {
		t.Fatalf("в БД %d вопросов, ожидалось 2", n)
	}
}

func TestTenderQAIntegration_RegistryOnlyAndPathNumber(t *testing.T) {
	f := newQAFixture(t)
	// Номер с пробелами в перечне, без расчёта: btrim и в якоре, и в пути.
	bare := "qa-reg-" + qaITRand()
	regID := f.registryRow("  "+bare+" ", "Только перечень")
	resp := f.anchor(f.alice, regID)
	resp.want(t, http.StatusOK)
	var a repository.QAAnchor
	resp.data(t, &a)
	if a.TenderNumber != bare || a.HasCalcTender || a.Title != "Только перечень" || a.ClientName != "Заказчик перечня" {
		t.Fatalf("якорь: %+v", a)
	}
	q := f.createQuestion(f.alice, "  "+bare+"  ", "Вопрос по записи перечня", nil)
	if q.TenderNumber != bare || q.Seq != 1 {
		t.Fatalf("вопрос: %+v", q.QAQuestion)
	}
	if items := f.listQuestions(f.bob, bare); len(items) != 1 {
		t.Fatalf("список по номеру: %+v", items)
	}
	f.do(f.bob, http.MethodGet, f.base(bare)+"/me", nil).want(t, http.StatusOK)
	f.do(f.bob, http.MethodGet, f.base(bare)+"/users", nil).want(t, http.StatusOK)
	// Позиция другого номера недопустима и здесь.
	var pos string
	f.scan(&pos, `INSERT INTO public.client_positions (tender_id, position_number, work_name)
		VALUES ($1::uuid, 1, 'Позиция другого номера') RETURNING id::text`, f.other)
	f.do(f.alice, http.MethodPost, f.base(bare)+"/questions",
		map[string]any{"text": "позиция чужого номера", "client_position_id": pos}).want(t, http.StatusUnprocessableEntity)

	// Номер с кириллицей, пробелом и «/» (%2F) — только из tenders: декодируется из пути.
	odd := "qa-№" + qaITRand() + " 5/а"
	f.newTender(odd, 1, "0 days")
	f.cleanupQA(odd)
	oq := f.createQuestion(f.alice, odd, "Вопрос по номеру со спецсимволами", nil)
	if oq.TenderNumber != odd {
		t.Fatalf("номер в вопросе: %q, ожидался %q", oq.TenderNumber, odd)
	}
	if items := f.listQuestions(f.bob, odd); len(items) != 1 || items[0].ID != oq.ID {
		t.Fatalf("список по спецномеру: %+v", items)
	}
	// Пустой/пробельный номер и неизвестный — 404.
	for _, num := range []string{" ", "qa-unknown-" + qaITRand()} {
		r := f.do(f.alice, http.MethodGet, f.base(num)+"/questions", nil)
		r.want(t, http.StatusNotFound)
		if r.code(t) != "QA_NOT_FOUND" {
			t.Errorf("%q: code=%s", num, r.code(t))
		}
	}
}
