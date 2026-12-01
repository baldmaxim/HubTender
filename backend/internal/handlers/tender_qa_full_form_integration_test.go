package handlers

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Полная форма для заказчика: любой участник, все исходящие вопросы кроме снятых, текущий ответ,
// без внутренних полей и без побочных эффектов.
func TestTenderQAIntegration_FullForm(t *testing.T) {
	f := newQAFixture(t)
	path := f.base(f.number) + "/form"

	// Нет вопросов — всё равно 200 с шапкой.
	f.do(f.nobody, http.MethodGet, path, nil).want(t, http.StatusForbidden)
	empty := f.do(f.bob, http.MethodGet, path, nil)
	empty.want(t, http.StatusOK)
	xf, err := excelize.OpenReader(bytes.NewReader(empty.Body.Bytes()))
	if err != nil {
		t.Fatalf("пустая форма не открывается: %v", err)
	}
	if v, _ := xf.GetCellValue("Вопросы", "E5"); v != "Ответ заказчика" {
		t.Errorf("шапка пустой формы: E5=%q", v)
	}
	_ = xf.Close()

	q1 := f.createQuestion(f.alice, f.number, "Какая марка бетона плиты?", map[string]any{
		"section": "КР", "doc_cipher": "ШИФР-7", "external_note": "Пояснение заказчику", "internal_note": "СЕКРЕТ-ЗАМЕТКА",
	})
	q2 := f.createQuestion(f.alice, f.number, "Нужна ли гидроизоляция парапетов?", nil)
	q3 := f.createQuestion(f.alice, f.number, "Снятый вопрос", nil)
	in := f.createQuestion(f.alice, f.number, "Вопрос заказчика", map[string]any{"direction": "incoming"})
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/"+q3.ID+"/actions",
		map[string]any{"action": "withdraw", "reason": "дубль", "row_version": q3.RowVersion}).want(t, http.StatusOK)
	f.do(f.bob, http.MethodPatch, f.base(f.number)+"/questions/"+q1.ID+"/decision",
		map[string]any{"row_version": q1.RowVersion, "decision_text": "СЕКРЕТ-РЕШЕНИЕ"}).want(t, http.StatusOK)
	ans := f.base(f.number) + "/questions/" + q1.ID + "/answers"
	f.do(f.bob, http.MethodPost, ans, map[string]any{"text": "СТАРЫЙ ответ B25"}).want(t, http.StatusCreated)
	f.do(f.coord, http.MethodPost, ans, map[string]any{"text": "Актуальный ответ B30"}).want(t, http.StatusCreated)
	f.upload(f.alice, f.number, "question", q1.ID, "внутренний.txt", []byte("x"), false).want(t, http.StatusCreated)
	f.upload(f.alice, f.number, "question", q1.ID, "внешний.txt", []byte("x"), true).want(t, http.StatusCreated)

	// Снимок состояния до запроса: статусы, пакеты, ответы, журнал, файлы.
	snapshot := func() string {
		return f.str(`SELECT
			(SELECT COALESCE(string_agg(id::text || status || row_version, ',' ORDER BY id), '') FROM public.tender_qa_questions WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_packages WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_answers WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_audit WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1)`, f.number)
	}
	before := snapshot()

	resp := f.do(f.bob, http.MethodGet, path, nil)
	resp.want(t, http.StatusOK)
	if ct := resp.Header().Get("Content-Type"); ct != qaXlsxContentType {
		t.Errorf("Content-Type: %s", ct)
	}
	if cd := resp.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") ||
		!strings.Contains(cd, "%D0%92%D0%BE%D0%BF%D1%80%D0%BE%D1%81%D1%8B%20%D0%B8%20%D0%BE%D1%82%D0%B2%D0%B5%D1%82%D1%8B.xlsx") {
		t.Errorf("Content-Disposition: %s", cd)
	}
	xf, err = excelize.OpenReader(bytes.NewReader(resp.Body.Bytes()))
	if err != nil {
		t.Fatalf("форма не открывается: %v", err)
	}
	defer xf.Close()
	get := func(c string) string { v, _ := xf.GetCellValue("Вопросы", c); return v }

	if a3 := get("A3"); strings.Contains(a3, "ID пакета") || strings.Contains(a3, "Пакет вопросов") || !strings.Contains(a3, "Тендер № "+f.number) {
		t.Errorf("A3: %s", a3)
	}
	if get("A6") != "1" || get("C6") != "Какая марка бетона плиты?\nПояснение: Пояснение заказчику\nВложение: внешний.txt" ||
		get("B6") != "КР, ШИФР-7" || get("E6") != "Актуальный ответ B30" {
		t.Errorf("строка 6: %q %q %q %q", get("A6"), get("B6"), get("C6"), get("E6"))
	}
	if get("A7") != "2" || get("C7") != q2.Text || get("E7") != "" || get("A8") != "" {
		t.Errorf("строка 7/8: %q %q %q %q", get("A7"), get("C7"), get("E7"), get("A8"))
	}
	rows, _ := xf.GetRows("Вопросы")
	all := new(strings.Builder)
	for _, r := range rows {
		all.WriteString(strings.Join(r, "\n"))
		all.WriteString("\n")
	}
	for _, bad := range []string{"СЕКРЕТ-РЕШЕНИЕ", "СЕКРЕТ-ЗАМЕТКА", "СТАРЫЙ ответ", q3.Text, in.Text, "внутренний.txt"} {
		if strings.Contains(all.String(), bad) {
			t.Errorf("в форме лишнее %q", bad)
		}
	}

	if after := snapshot(); after != before {
		t.Fatalf("форма изменила данные:\nдо    %s\nпосле %s", before, after)
	}
}
