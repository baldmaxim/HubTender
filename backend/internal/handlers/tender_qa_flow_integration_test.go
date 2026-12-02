package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

func (f *qaFixture) action(user, number, qid, action, reason string, rv int) qaResp {
	body := map[string]any{"action": action, "row_version": rv}
	if reason != "" {
		body["reason"] = reason
	}
	return f.do(user, http.MethodPost, f.base(number)+"/questions/"+qid+"/actions", body)
}

func TestTenderQAIntegration_StatusFlowAndVersions(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Исходный вопрос", map[string]any{
		"section": "АР", "doc_cipher": "ШИФР-1", "external_note": "Пояснение", "internal_note": "Внутреннее",
	})
	if q.Status != "draft" || q.Direction != "outgoing" || q.CurrentVersion != 1 || q.AuthorID == nil || *q.AuthorID != f.alice {
		t.Fatalf("создание: %+v", q.QAQuestion)
	}
	// submit: draft → review (автор), approve — только координатор.
	resp := f.action(f.alice, f.number, q.ID, "submit", "", q.RowVersion)
	resp.want(t, http.StatusOK)
	var cur repository.QAQuestionItem
	resp.data(t, &cur)
	if cur.Status != "review" {
		t.Fatalf("submit: %s", cur.Status)
	}
	f.action(f.alice, f.number, q.ID, "approve", "", cur.RowVersion).want(t, http.StatusForbidden)
	resp = f.action(f.coord, f.number, q.ID, "approve", "", cur.RowVersion)
	resp.want(t, http.StatusOK)
	resp.data(t, &cur)
	if cur.Status != "ready" {
		t.Fatalf("approve: %s", cur.Status)
	}
	// Автор-не-координатор правит готовый вопрос — возврат на проверку.
	resp = f.do(f.alice, http.MethodPatch, f.base(f.number)+"/questions/"+q.ID,
		map[string]any{"row_version": cur.RowVersion, "text": "Уточнённый вопрос", "basis": "п. 5"})
	resp.want(t, http.StatusOK)
	resp.data(t, &cur)
	if cur.Status != "review" || cur.Text != "Уточнённый вопрос" || cur.Basis == nil || *cur.Basis != "п. 5" {
		t.Fatalf("правка ready: %+v", cur.QAQuestion)
	}
	// return без причины — 422; с причиной — draft.
	f.action(f.coord, f.number, q.ID, "return", "", cur.RowVersion).want(t, http.StatusUnprocessableEntity)
	resp = f.action(f.coord, f.number, q.ID, "return", "Нужны размеры", cur.RowVersion)
	resp.want(t, http.StatusOK)
	resp.data(t, &cur)
	if cur.Status != "draft" || cur.ReturnReason == nil || *cur.ReturnReason != "Нужны размеры" {
		t.Fatalf("return: %+v", cur.QAQuestion)
	}
	// Чужой (Боб) не автор и не координатор — правка запрещена.
	f.do(f.bob, http.MethodPatch, f.base(f.number)+"/questions/"+q.ID,
		map[string]any{"row_version": cur.RowVersion, "text": "чужая правка"}).want(t, http.StatusForbidden)

	// Новая версия — только после отправки; до — 409 QA_INVALID_STATE.
	vpath := f.base(f.number) + "/questions/" + q.ID + "/versions"
	resp = f.do(f.alice, http.MethodPost, vpath, map[string]any{"row_version": cur.RowVersion, "text": "v2"})
	resp.want(t, http.StatusConflict)
	if c := resp.code(t); c != "QA_INVALID_STATE" {
		t.Fatalf("code=%s", c)
	}
	// PATCH отправленного вопроса без ответа — автору можно, статус остаётся sent.
	f.exec(`UPDATE public.tender_qa_questions SET status = 'sent' WHERE id = $1::uuid`, q.ID)
	resp = f.do(f.alice, http.MethodPatch, f.base(f.number)+"/questions/"+q.ID,
		map[string]any{"row_version": cur.RowVersion, "basis": "п. 7 (после отправки)"})
	resp.want(t, http.StatusOK)
	resp.data(t, &cur)
	if cur.Status != "sent" || cur.Basis == nil || *cur.Basis != "п. 7 (после отправки)" {
		t.Fatalf("правка sent: %+v", cur.QAQuestion)
	}
	// С частичным ответом — 409.
	f.exec(`UPDATE public.tender_qa_questions SET status = 'partial' WHERE id = $1::uuid`, q.ID)
	f.do(f.alice, http.MethodPatch, f.base(f.number)+"/questions/"+q.ID,
		map[string]any{"row_version": cur.RowVersion, "basis": "после ответа"}).want(t, http.StatusConflict)
	resp = f.do(f.alice, http.MethodPost, vpath, map[string]any{"row_version": cur.RowVersion, "text": "Версия два", "section": "КР"})
	resp.want(t, http.StatusCreated)
	resp.data(t, &cur)
	if cur.CurrentVersion != 2 || cur.Status != "review" || cur.Text != "Версия два" || cur.Section == nil || *cur.Section != "КР" {
		t.Fatalf("версия 2: %+v", cur.QAQuestion)
	}

	// Карточка: версии, пустые массивы вместо null, журнал.
	resp = f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil)
	resp.want(t, http.StatusOK)
	raw := resp.Body.String()
	for _, key := range []string{`"answers":[]`, `"packages":[]`, `"clarifications":[]`, `"attachments":[]`, `"last_answer":null`} {
		if !strings.Contains(raw, key) {
			t.Errorf("в карточке нет %s", key)
		}
	}
	var card repository.QAQuestionCard
	resp.data(t, &card)
	if len(card.Versions) != 2 || card.Versions[0].Text != "Уточнённый вопрос" || card.Versions[1].Text != "Версия два" {
		t.Fatalf("версии: %+v", card.Versions)
	}
	if card.Versions[0].Section == nil || *card.Versions[0].Section != "АР" {
		t.Errorf("снимок версии 1 потерял раздел: %+v", card.Versions[0])
	}
	if len(card.Audit) < 5 || card.Audit[0].Action != "question.version" {
		t.Errorf("журнал: %+v", card.Audit)
	}
	// Фильтры списка.
	var list []repository.QAQuestionItem
	resp = f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions?status=review,draft&q="+"Версия", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &list)
	if len(list) != 1 || list[0].ID != q.ID {
		t.Fatalf("фильтр: %d", len(list))
	}
	f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions?status=bogus", nil).want(t, http.StatusUnprocessableEntity)
	f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions?responsible_id=not-uuid", nil).want(t, http.StatusUnprocessableEntity)
}

func TestTenderQAIntegration_PackageLocksAndWithdraw(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос в пакете", nil)
	// Имитация сформированного пакета (его логику делает следующий шаг).
	var pkg, ver string
	f.scan(&pkg, `INSERT INTO public.tender_qa_packages (tender_number, number, public_id, template_version)
		VALUES ($1, 1, 'TH-P-' || upper(substr(md5(random()::text), 1, 8)), 'base-v1') RETURNING id::text`, f.number)
	f.scan(&ver, `SELECT id::text FROM public.tender_qa_question_versions WHERE question_id = $1::uuid`, q.ID)
	f.exec(`INSERT INTO public.tender_qa_package_items (package_id, question_id, question_version_id, form_no, external_id, text_snapshot)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 1, 'TH-' || upper(substr(md5(random()::text), 1, 8)), 'Вопрос в пакете')`, pkg, q.ID, ver)
	f.exec(`UPDATE public.tender_qa_questions SET status = 'ready' WHERE id = $1::uuid`, q.ID)

	path := f.base(f.number) + "/questions/" + q.ID
	resp := f.do(f.coord, http.MethodPatch, path, map[string]any{"row_version": 1, "text": "правка в пакете"})
	resp.want(t, http.StatusConflict)
	if c := resp.code(t); c != "QA_LOCKED_IN_PACKAGE" {
		t.Fatalf("code=%s", c)
	}
	if c := f.action(f.coord, f.number, q.ID, "return", "x", 1); c.Code != http.StatusConflict || c.code(t) != "QA_LOCKED_IN_PACKAGE" {
		t.Fatalf("return: %d %s", c.Code, c.Body.String())
	}
	if c := f.action(f.coord, f.number, q.ID, "withdraw", "x", 1); c.Code != http.StatusConflict || c.code(t) != "QA_LOCKED_IN_PACKAGE" {
		t.Fatalf("withdraw (formed): %d %s", c.Code, c.Body.String())
	}
	// Внутренние поля в пакете править можно.
	f.do(f.coord, http.MethodPatch, path, map[string]any{"row_version": 1, "internal_note": "заметка"}).want(t, http.StatusOK)
	// Пакет отправлен — снять вопрос можно.
	f.exec(`UPDATE public.tender_qa_packages SET status = 'sent' WHERE id = $1::uuid`, pkg)
	resp = f.action(f.coord, f.number, q.ID, "withdraw", "дубль", 2)
	resp.want(t, http.StatusOK)

	// Список показывает пакет.
	var list []repository.QAQuestionItem
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions?package_id="+pkg, nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &list)
	if len(list) != 1 || len(list[0].Packages) != 1 || list[0].Packages[0].FormNo != 1 || list[0].Status != "withdrawn" {
		t.Fatalf("список с пакетом: %+v", list)
	}
}

func TestTenderQAIntegration_Attachments(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос с вложениями", nil)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01")

	// Опасное содержимое с путём в имени: имя очищается, тип — по содержимому.
	resp := f.upload(f.alice, f.number, "question", q.ID, `..\..\evil/страница.html`, []byte("<html><script>alert(1)</script></html>"), true)
	resp.want(t, http.StatusCreated)
	var html repository.QAAttachmentMeta
	resp.data(t, &html)
	if html.FileName != "страница.html" || html.Mime != "text/html" || html.Inline || !html.IsExternal {
		t.Fatalf("html-вложение: %+v", html)
	}
	dl := f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+html.ID+"?disposition=inline", nil)
	dl.want(t, http.StatusOK)
	if dl.Header().Get("X-Content-Type-Options") != "nosniff" || dl.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("заголовки html: %v", dl.Header())
	}

	// png: inline только по явному запросу.
	resp = f.upload(f.alice, f.number, "question", q.ID, "скан.png", png, false)
	resp.want(t, http.StatusCreated)
	var img repository.QAAttachmentMeta
	resp.data(t, &img)
	if img.Mime != "image/png" || !img.Inline {
		t.Fatalf("png-вложение: %+v", img)
	}
	dl = f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+img.ID, nil)
	if dl.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("png без disposition: %v", dl.Header())
	}
	dl = f.do(f.bob, http.MethodGet, f.base(f.number)+"/attachments/"+img.ID+"?disposition=inline", nil)
	if !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "inline;") || dl.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("png inline: %v", dl.Header())
	}
	// Условный запрос.
	etag := dl.Header().Get("ETag")
	req := f.doWithHeader(f.bob, f.base(f.number)+"/attachments/"+img.ID, "If-None-Match", etag)
	req.want(t, http.StatusNotModified)

	// Вложения в карточке и счётчик.
	var card repository.QAQuestionCard
	resp = f.do(f.bob, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil)
	resp.data(t, &card)
	if card.AttachmentsCount != 2 || len(card.Attachments) != 2 {
		t.Fatalf("вложений в карточке: %d/%d", card.AttachmentsCount, len(card.Attachments))
	}

	// Пустой файл, чужой владелец, неизвестный тип владельца.
	f.upload(f.alice, f.number, "question", q.ID, "e.txt", nil, false).want(t, http.StatusUnprocessableEntity)
	f.upload(f.alice, f.number, "question", "00000000-0000-0000-0000-00000000dead", "a.txt", []byte("x"), false).want(t, http.StatusNotFound)
	f.upload(f.alice, f.number, "bogus", q.ID, "a.txt", []byte("x"), false).want(t, http.StatusUnprocessableEntity)
	// Ответы — только координатор.
	f.upload(f.alice, f.number, "answer", q.ID, "a.txt", []byte("x"), false).want(t, http.StatusForbidden)
	// Больше 15 МБ — 413.
	big := make([]byte, 15<<20+1)
	f.upload(f.alice, f.number, "question", q.ID, "big.bin", big, false).want(t, http.StatusRequestEntityTooLarge)

	// Удаление: чужой — 403, автор — 204, координатор — 204.
	f.do(f.bob, http.MethodDelete, f.base(f.number)+"/attachments/"+img.ID, nil).want(t, http.StatusForbidden)
	f.do(f.alice, http.MethodDelete, f.base(f.number)+"/attachments/"+img.ID, nil).want(t, http.StatusNoContent)
	f.do(f.coord, http.MethodDelete, f.base(f.number)+"/attachments/"+html.ID, nil).want(t, http.StatusNoContent)
	f.do(f.coord, http.MethodDelete, f.base(f.number)+"/attachments/"+html.ID, nil).want(t, http.StatusNotFound)
}

func TestTenderQAIntegration_ClarificationsAndLinks(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос для связи", nil)
	cpath := f.base(f.number) + "/clarifications"

	f.do(f.alice, http.MethodPost, cpath, map[string]any{"kind": "tz_edit"}).want(t, http.StatusUnprocessableEntity)
	f.do(f.alice, http.MethodPost, cpath, map[string]any{"kind": "other", "section": "АР"}).want(t, http.StatusUnprocessableEntity)
	resp := f.do(f.alice, http.MethodPost, cpath, map[string]any{
		"kind": "tz_edit", "section": "АР", "appendix": "Прил. 1 п. 3", "original_text": "было", "proposed_text": "стало",
	})
	resp.want(t, http.StatusCreated)
	var c repository.QAClarification
	resp.data(t, &c)
	if c.Seq != 1 || c.ExecStatus != "open" || c.RowVersion != 1 || len(c.Links) != 0 {
		t.Fatalf("уточнение: %+v", c)
	}
	// Конфликт версии.
	resp = f.do(f.bob, http.MethodPatch, cpath+"/"+c.ID, map[string]any{"row_version": 1, "exec_status": "in_progress"})
	resp.want(t, http.StatusOK)
	resp = f.do(f.alice, http.MethodPatch, cpath+"/"+c.ID, map[string]any{"row_version": 1, "note": "поздно"})
	resp.want(t, http.StatusConflict)
	if resp.code(t) != "QA_CONFLICT" || !strings.Contains(resp.Body.String(), `"exec_status":"in_progress"`) {
		t.Fatalf("конфликт уточнения: %s", resp.Body.String())
	}
	// Связи: свой вопрос — да, чужой — 422.
	lpath := cpath + "/" + c.ID + "/links"
	resp = f.do(f.alice, http.MethodPut, lpath, map[string]any{"links": []map[string]any{{"question_id": q.ID}}})
	resp.want(t, http.StatusOK)
	resp.data(t, &c)
	if len(c.Links) != 1 || c.Links[0].QuestionID != q.ID || c.Links[0].QuestionSeq != q.Seq {
		t.Fatalf("связи: %+v", c.Links)
	}
	oq := f.createQuestion(f.alice, f.otherNum, "Чужой", nil)
	f.do(f.alice, http.MethodPut, lpath, map[string]any{"links": []map[string]any{{"question_id": oq.ID}}}).want(t, http.StatusUnprocessableEntity)
	f.do(f.alice, http.MethodPut, lpath, map[string]any{"links": []map[string]any{{"question_id": q.ID, "answer_id": "00000000-0000-0000-0000-00000000dead"}}}).
		want(t, http.StatusUnprocessableEntity)

	// Создание связанного вопроса.
	resp = f.do(f.bob, http.MethodPost, cpath+"/"+c.ID+"/question", map[string]any{"text": "Вопрос из уточнения"})
	resp.want(t, http.StatusCreated)
	var out struct {
		Question      repository.QAQuestionItem  `json:"question"`
		Clarification repository.QAClarification `json:"clarification"`
	}
	resp.data(t, &out)
	if out.Question.Status != "draft" || len(out.Clarification.Links) != 2 {
		t.Fatalf("вопрос из уточнения: %+v / links=%d", out.Question.QAQuestion, len(out.Clarification.Links))
	}
	// В карточке вопроса видно уточнение.
	var card repository.QAQuestionCard
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q.ID, nil)
	resp.data(t, &card)
	if len(card.Clarifications) != 1 || card.Clarifications[0].ID != c.ID {
		t.Fatalf("уточнения в карточке: %+v", card.Clarifications)
	}
	// Удаление: Боб не автор — 403; автор — 204.
	f.do(f.bob, http.MethodDelete, cpath+"/"+c.ID, nil).want(t, http.StatusForbidden)
	f.do(f.alice, http.MethodDelete, cpath+"/"+c.ID+"?row_version=1", nil).want(t, http.StatusConflict)
	f.do(f.alice, http.MethodDelete, cpath+"/"+c.ID, nil).want(t, http.StatusNoContent)
	f.do(f.alice, http.MethodGet, cpath, nil).want(t, http.StatusOK)
}

func TestTenderQAIntegration_AnchorUsersPositions(t *testing.T) {
	f := newQAFixture(t)
	var regID string
	f.scan(&regID, `SELECT id::text FROM public.tender_registry WHERE tender_number = $1`, f.number)
	f.exec(`UPDATE public.tender_registry SET object_address = 'г. Тест, ул. Якорная' WHERE id = $1::uuid`, regID)

	var a repository.QAAnchor
	resp := f.do(f.alice, http.MethodGet, "/api/v1/tender-registry/"+regID+"/qa-anchor", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &a)
	if a.CalcTenderID == nil || *a.CalcTenderID != f.v2 || !a.HasCalcTender || a.TenderNumber != f.number ||
		a.ClientName != "Заказчик QA" || a.ObjectAddress == nil || *a.ObjectAddress != "г. Тест, ул. Якорная" {
		t.Fatalf("якорь: %+v", a)
	}
	f.do(f.nobody, http.MethodGet, "/api/v1/tender-registry/"+regID+"/qa-anchor", nil).want(t, http.StatusForbidden)

	// Запись перечня без расчёта — якорь есть, расчёта нет; без номера — 404 QA_NO_TENDER_NUMBER.
	noCalcNum := "qa-none-" + qaITRand()
	var noCalc, noNumber string
	f.scan(&noCalc, `INSERT INTO public.tender_registry (title, client_name, sort_order, tender_number)
		VALUES ('Без расчёта', 'Z', (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM public.tender_registry), $1) RETURNING id::text`, noCalcNum)
	f.scan(&noNumber, `INSERT INTO public.tender_registry (title, client_name, sort_order)
		VALUES ('Без номера', 'Z', (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM public.tender_registry)) RETURNING id::text`)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM public.tender_registry WHERE id = ANY($1::uuid[])`, []string{noCalc, noNumber})
	})
	resp = f.do(f.alice, http.MethodGet, "/api/v1/tender-registry/"+noCalc+"/qa-anchor", nil)
	resp.want(t, http.StatusOK)
	var nc repository.QAAnchor
	resp.data(t, &nc)
	if nc.HasCalcTender || nc.CalcTenderID != nil || nc.TenderNumber != noCalcNum || nc.Title != "Без расчёта" || nc.ClientName != "Z" {
		t.Fatalf("якорь без расчёта: %+v", nc)
	}
	resp = f.do(f.alice, http.MethodGet, "/api/v1/tender-registry/"+noNumber+"/qa-anchor", nil)
	resp.want(t, http.StatusNotFound)
	if resp.code(t) != "QA_NO_TENDER_NUMBER" || !strings.Contains(resp.Body.String(), "В карточке не указан номер тендера") {
		t.Fatalf("без номера: %s", resp.Body.String())
	}
	f.do(f.alice, http.MethodGet, "/api/v1/tender-registry/00000000-0000-0000-0000-00000000dead/qa-anchor", nil).want(t, http.StatusNotFound)

	// Пользователи: участники есть, «никто» (без /tenders) — нет.
	var users []repository.QAUser
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/users", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &users)
	seen := map[string]bool{}
	for _, u := range users {
		seen[u.ID] = true
	}
	if !seen[f.alice] || !seen[f.bob] || !seen[f.coord] || seen[f.nobody] {
		t.Fatalf("участники: alice=%v bob=%v coord=%v nobody=%v", seen[f.alice], seen[f.bob], seen[f.coord], seen[f.nobody])
	}

	// Позиции — последней версии (v2), не v1.
	f.exec(`INSERT INTO public.client_positions (tender_id, position_number, work_name) VALUES
		($1::uuid, 1, 'Плита v1'), ($2::uuid, 1, 'Плита v2'), ($2::uuid, 2, 'Стены v2')`, f.v1, f.v2)
	var pos []repository.QAPosition
	resp = f.do(f.alice, http.MethodGet, f.base(f.number)+"/positions?q=плит", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &pos)
	if len(pos) != 1 || pos[0].WorkName != "Плита v2" {
		t.Fatalf("позиции: %+v", pos)
	}
}
