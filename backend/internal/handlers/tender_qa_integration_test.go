package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestTenderQAIntegration_ConcurrentCreateUniqueSeq(t *testing.T) {
	f := newQAFixture(t)
	const perUser = 8
	type result struct {
		code int
		seq  int
		num  string
		body string
	}
	results := make(chan result, perUser*2)
	var wg sync.WaitGroup
	// Два участника шлют по номеру, один — с пробелами по краям (%20): проверяет
	// btrim номера и advisory-блокировку по нему.
	for _, who := range []struct{ user, tender string }{{f.alice, f.number}, {f.bob, " " + f.number + " "}} {
		for i := 0; i < perUser; i++ {
			wg.Add(1)
			go func(user, tender string, i int) {
				defer wg.Done()
				resp := f.do(user, http.MethodPost, f.base(tender)+"/questions",
					map[string]any{"text": fmt.Sprintf("Вопрос %s-%d", user[:4], i)})
				r := result{code: resp.Code, body: resp.Body.String()}
				if resp.Code == http.StatusCreated {
					var q repository.QAQuestionItem
					resp.data(t, &q)
					r.seq, r.num = q.Seq, q.TenderNumber
				}
				results <- r
			}(who.user, who.tender, i)
		}
	}
	wg.Wait()
	close(results)

	var seqs []int
	for r := range results {
		if r.code != http.StatusCreated {
			t.Fatalf("параллельное создание дало %d: %s", r.code, r.body)
		}
		if r.num != f.number {
			t.Errorf("вопрос сохранён на %q, ожидался %q", r.num, f.number)
		}
		seqs = append(seqs, r.seq)
	}
	sort.Ints(seqs)
	for i, s := range seqs {
		if s != i+1 {
			t.Fatalf("seq должны быть 1..%d без дыр и дублей, получено %v", perUser*2, seqs)
		}
	}
	// Список видит все вопросы.
	resp := f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions", nil)
	resp.want(t, http.StatusOK)
	var items []repository.QAQuestionItem
	resp.data(t, &items)
	if len(items) != perUser*2 {
		t.Fatalf("в списке %d вопросов, ожидалось %d", len(items), perUser*2)
	}
}

func TestTenderQAIntegration_AccessRules(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос для проверки доступа", nil)
	up := f.upload(f.alice, f.number, "question", q.ID, "скан.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), true)
	up.want(t, http.StatusCreated)
	var att repository.QAAttachmentMeta
	up.data(t, &att)

	// Пользователь без /tenders: 403 QA_FORBIDDEN на список и на скачивание вложения.
	for _, path := range []string{
		f.base(f.number) + "/questions", f.base(f.number) + "/questions/" + q.ID,
		f.base(f.number) + "/attachments/" + att.ID, f.base(f.number) + "/users", f.base(f.number) + "/positions",
		f.base(f.number) + "/clarifications",
	} {
		resp := f.do(f.nobody, http.MethodGet, path, nil)
		resp.want(t, http.StatusForbidden)
		if c := resp.code(t); c != "QA_FORBIDDEN" {
			t.Errorf("%s: code=%s", path, c)
		}
	}
	f.do(f.nobody, http.MethodPost, f.base(f.number)+"/questions", map[string]any{"text": "x"}).want(t, http.StatusForbidden)

	// Токен OAuth/MCP — 403 даже для администратора.
	rec := f.doDelegated(f.coord, f.base(f.number)+"/questions")
	rec.want(t, http.StatusForbidden)

	// me: не участник получает флаги false, участник/координатор — true.
	var me struct {
		IsParticipant bool   `json:"is_participant"`
		IsCoordinator bool   `json:"is_coordinator"`
		UserID        string `json:"user_id"`
	}
	resp := f.do(f.nobody, http.MethodGet, f.base(f.number)+"/me", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &me)
	if me.IsParticipant || me.IsCoordinator || me.UserID != f.nobody {
		t.Errorf("me(nobody) = %+v", me)
	}
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/me", nil)
	resp.data(t, &me)
	if !me.IsParticipant || me.IsCoordinator {
		t.Errorf("me(alice) = %+v", me)
	}
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/me", nil)
	resp.data(t, &me)
	if !me.IsParticipant || !me.IsCoordinator {
		t.Errorf("me(coord) = %+v", me)
	}
	// Без авторизации — 401.
	f.do("", http.MethodGet, f.base(f.number)+"/me", nil).want(t, http.StatusUnauthorized)

	// Участник может скачать.
	f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+att.ID, nil).want(t, http.StatusOK)
}

func (f *qaFixture) doDelegated(user, path string) qaResp {
	f.t.Helper()
	return f.doWithHeader(user, path, "X-Test-Delegated", "1")
}

func TestTenderQAIntegration_OptimisticConflict(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Исходный текст", nil)
	path := f.base(f.number) + "/questions/" + q.ID

	resp := f.do(f.alice, http.MethodPatch, path, map[string]any{"row_version": q.RowVersion, "text": "Правка Алисы"})
	resp.want(t, http.StatusOK)
	var upd repository.QAQuestionItem
	resp.data(t, &upd)
	if upd.RowVersion != q.RowVersion+1 || upd.Text != "Правка Алисы" {
		t.Fatalf("после правки: %+v", upd.QAQuestion)
	}

	// Вторая правка по старой версии — 409 QA_CONFLICT с актуальной записью.
	resp = f.do(f.coord, http.MethodPatch, path, map[string]any{"row_version": q.RowVersion, "text": "Правка координатора"})
	resp.want(t, http.StatusConflict)
	if c := resp.code(t); c != "QA_CONFLICT" {
		t.Fatalf("code=%s", c)
	}
	var body struct {
		Current repository.QAQuestionItem `json:"current"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Current.ID != q.ID || body.Current.RowVersion != upd.RowVersion || body.Current.Text != "Правка Алисы" {
		t.Fatalf("current неактуален: %+v", body.Current.QAQuestion)
	}

	// Без row_version — 422.
	resp = f.do(f.alice, http.MethodPatch, path, map[string]any{"text": "без версии"})
	resp.want(t, http.StatusUnprocessableEntity)
	if c := resp.code(t); c != "QA_VALIDATION" {
		t.Fatalf("code=%s", c)
	}
}

func TestTenderQAIntegration_CloseNeedsDecision(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос на закрытие", nil)
	// Статус sent/answered выставляет пакетный шаг; здесь — напрямую в БД.
	f.exec(`UPDATE public.tender_qa_questions SET status = 'answered' WHERE id = $1::uuid`, q.ID)
	path := f.base(f.number) + "/questions/" + q.ID

	resp := f.do(f.alice, http.MethodPost, path+"/actions", map[string]any{"action": "close", "row_version": q.RowVersion})
	resp.want(t, http.StatusUnprocessableEntity)
	if c := resp.code(t); c != "QA_CLOSE_NEEDS_DECISION" {
		t.Fatalf("code=%s", c)
	}

	// Решение без текста, но «принято к сведению» тоже разрешает закрытие.
	resp = f.do(f.bob, http.MethodPatch, path+"/decision", map[string]any{"row_version": q.RowVersion, "acknowledged": true})
	resp.want(t, http.StatusOK)
	var dec repository.QAQuestionItem
	resp.data(t, &dec)
	if !dec.Acknowledged || dec.DecisionBy == nil || *dec.DecisionBy != f.bob || dec.DecisionAt == nil {
		t.Fatalf("решение не записано: %+v", dec.QAQuestion)
	}
	resp = f.do(f.alice, http.MethodPost, path+"/actions", map[string]any{"action": "close", "row_version": dec.RowVersion})
	resp.want(t, http.StatusOK)
	var closed repository.QAQuestionItem
	resp.data(t, &closed)
	if closed.Status != "closed" || closed.ClosedAt == nil {
		t.Fatalf("не закрыт: %+v", closed.QAQuestion)
	}
	// reopen — координатор; автор не может.
	f.do(f.alice, http.MethodPost, path+"/actions", map[string]any{"action": "reopen", "row_version": closed.RowVersion}).want(t, http.StatusForbidden)
	resp = f.do(f.coord, http.MethodPost, path+"/actions", map[string]any{"action": "reopen", "row_version": closed.RowVersion})
	resp.want(t, http.StatusOK)
	var re repository.QAQuestionItem
	resp.data(t, &re)
	if re.Status != "sent" || re.ClosedAt != nil {
		t.Fatalf("reopen без ответов должен вернуть sent: %+v", re.QAQuestion)
	}
}

func TestTenderQAIntegration_ForeignTenderIsNotFound(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос тендера A", nil)
	up := f.upload(f.alice, f.number, "question", q.ID, "a.txt", []byte("hello"), false)
	up.want(t, http.StatusCreated)
	var att repository.QAAttachmentMeta
	up.data(t, &att)

	// Тот же участник, но через ДРУГОЙ тендер: всё чужое — 404.
	otherQ := f.base(f.otherNum) + "/questions/" + q.ID
	f.do(f.alice, http.MethodGet, otherQ, nil).want(t, http.StatusNotFound)
	f.do(f.alice, http.MethodPatch, otherQ, map[string]any{"row_version": 1, "text": "x"}).want(t, http.StatusNotFound)
	f.do(f.alice, http.MethodPost, otherQ+"/actions", map[string]any{"row_version": 1, "action": "submit"}).want(t, http.StatusNotFound)
	f.do(f.alice, http.MethodPatch, otherQ+"/decision", map[string]any{"row_version": 1, "acknowledged": true}).want(t, http.StatusNotFound)
	f.do(f.alice, http.MethodGet, f.base(f.otherNum)+"/attachments/"+att.ID, nil).want(t, http.StatusNotFound)
	f.do(f.alice, http.MethodDelete, f.base(f.otherNum)+"/attachments/"+att.ID, nil).want(t, http.StatusNotFound)
	// Вложение на чужой вопрос не создаётся.
	f.upload(f.alice, f.otherNum, "question", q.ID, "b.txt", []byte("x"), false).want(t, http.StatusNotFound)
	// Несуществующий номер: ни в перечне, ни в расчётах.
	resp404 := f.do(f.alice, http.MethodGet, f.base("qa-no-such-"+qaITRand())+"/questions", nil)
	resp404.want(t, http.StatusNotFound)
	if resp404.code(t) != "QA_NOT_FOUND" {
		t.Errorf("code=%s", resp404.code(t))
	}

	var list []repository.QAQuestionItem
	resp := f.do(f.alice, http.MethodGet, f.base(f.otherNum)+"/questions", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &list)
	if len(list) != 0 {
		t.Fatalf("в чужом тендере %d вопросов", len(list))
	}
	// Ссылки в теле на чужие сущности — 422.
	oq := f.createQuestion(f.alice, f.otherNum, "Вопрос тендера B", nil)
	resp = f.do(f.alice, http.MethodPost, f.base(f.number)+"/questions",
		map[string]any{"text": "ссылка на чужого родителя", "parent_question_id": oq.ID})
	resp.want(t, http.StatusUnprocessableEntity)
	var pos string
	f.scan(&pos, `INSERT INTO public.client_positions (tender_id, position_number, work_name)
		VALUES ($1::uuid, 1, 'Позиция другого тендера') RETURNING id::text`, f.other)
	resp = f.do(f.alice, http.MethodPost, f.base(f.number)+"/questions",
		map[string]any{"text": "позиция чужого тендера", "client_position_id": pos})
	resp.want(t, http.StatusUnprocessableEntity)
	// Позиция ЛЮБОЙ версии того же номера допустима.
	var pos2 string
	f.scan(&pos2, `INSERT INTO public.client_positions (tender_id, position_number, work_name)
		VALUES ($1::uuid, 7, 'Позиция v2') RETURNING id::text`, f.v2)
	good := f.createQuestion(f.alice, f.number, "позиция версии 2", map[string]any{"client_position_id": pos2})
	if good.ClientPosition == nil || good.ClientPosition.WorkName != "Позиция v2" {
		t.Fatalf("позиция не подтянулась: %+v", good.ClientPosition)
	}
}
