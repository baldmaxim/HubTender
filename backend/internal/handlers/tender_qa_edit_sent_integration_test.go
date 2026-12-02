package handlers

import (
	"net/http"
	"testing"
)

// Правка вопроса без ответа (в том числе отправленного) и его вложения.
func TestTenderQAIntegration_EditSentAndAttachments(t *testing.T) {
	f := newQAFixture(t)
	q := f.createQuestion(f.alice, f.number, "Вопрос автора", nil)
	path := f.base(f.number) + "/questions/" + q.ID
	setStatus := func(st string) {
		f.exec(`UPDATE public.tender_qa_questions SET status = $2 WHERE id = $1::uuid`, q.ID, st)
	}
	data := []byte("содержимое файла")

	// Отправлен: автор загружает (201), чужой участник — 403, координатор — 201.
	setStatus("sent")
	f.upload(f.alice, f.number, "question", q.ID, "a.txt", data, true).want(t, http.StatusCreated)
	f.upload(f.bob, f.number, "question", q.ID, "b.txt", data, true).want(t, http.StatusForbidden)
	resp := f.upload(f.coord, f.number, "question", q.ID, "c.txt", data, true)
	resp.want(t, http.StatusCreated)

	// Отправленный пакет правку sent-вопроса не блокирует.
	var pkg, ver string
	f.scan(&pkg, `INSERT INTO public.tender_qa_packages (tender_number, number, public_id, template_version)
		VALUES ($1, 1, 'TH-P-' || upper(substr(md5(random()::text), 1, 8)), 'base-v1') RETURNING id::text`, f.number)
	f.scan(&ver, `SELECT id::text FROM public.tender_qa_question_versions WHERE question_id = $1::uuid`, q.ID)
	f.exec(`INSERT INTO public.tender_qa_package_items (package_id, question_id, question_version_id, form_no, external_id, text_snapshot)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 1, 'TH-' || upper(substr(md5(random()::text), 1, 8)), 'Вопрос автора')`, pkg, q.ID, ver)
	f.exec(`UPDATE public.tender_qa_packages SET status = 'sent' WHERE id = $1::uuid`, pkg)
	f.do(f.alice, http.MethodPatch, path, map[string]any{"row_version": 1, "text": "Правка после отправки"}).want(t, http.StatusOK)
	f.do(f.bob, http.MethodPatch, path, map[string]any{"row_version": 2, "text": "чужая правка"}).want(t, http.StatusForbidden)

	// Удаление своего вложения автором в sent — можно.
	var att struct{ ID string }
	resp = f.upload(f.alice, f.number, "question", q.ID, "d.txt", data, true)
	resp.want(t, http.StatusCreated)
	resp.data(t, &att)
	f.do(f.alice, http.MethodDelete, f.base(f.number)+"/attachments/"+att.ID, nil).want(t, http.StatusNoContent)

	// После ответа автор не загружает и не удаляет; координатор — может.
	resp = f.upload(f.alice, f.number, "question", q.ID, "e.txt", data, true)
	resp.want(t, http.StatusCreated)
	resp.data(t, &att)
	setStatus("answered")
	resp = f.upload(f.alice, f.number, "question", q.ID, "f.txt", data, true)
	resp.want(t, http.StatusConflict)
	if c := resp.code(t); c != "QA_INVALID_STATE" {
		t.Fatalf("code=%s", c)
	}
	f.do(f.alice, http.MethodDelete, f.base(f.number)+"/attachments/"+att.ID, nil).want(t, http.StatusConflict)
	f.upload(f.coord, f.number, "question", q.ID, "g.txt", data, true).want(t, http.StatusCreated)
	f.do(f.coord, http.MethodDelete, f.base(f.number)+"/attachments/"+att.ID, nil).want(t, http.StatusNoContent)

	// Снятый вопрос: вложения не принимаются даже от координатора.
	setStatus("withdrawn")
	f.upload(f.coord, f.number, "question", q.ID, "h.txt", data, true).want(t, http.StatusConflict)
}
