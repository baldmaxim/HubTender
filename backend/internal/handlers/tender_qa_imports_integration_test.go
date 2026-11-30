package handlers

import (
	"bytes"
	"image/color"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
)

// qaFormRow — строка ответного файла: № | раздел | вопрос | основание | ответ | ID.
type qaFormRow [6]string

// qaReplyFile переписывает строки формы с 6-й: переставленные строки, пропавший ID, чужой ID.
func qaReplyFile(t *testing.T, form []byte, rows []qaFormRow, imageCell string) []byte {
	t.Helper()
	xf, err := excelize.OpenReader(bytes.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	defer xf.Close()
	for i, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, 6+i)
			if err := xf.SetCellStr("Вопросы", cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if imageCell != "" {
		if err := xf.AddPictureFromBytes("Вопросы", imageCell, &excelize.Picture{
			Extension: ".png", File: qaTestPNG(t, color.RGBA{B: 220, A: 255}),
			Format: &excelize.GraphicOptions{Positioning: "oneCell"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := xf.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (f *qaFixture) parseDefault(number, sid string, up services.QAXlsxUpload) services.QAImportResponse {
	f.t.Helper()
	d := up.Sheets[0].Detected
	resp := f.do(f.coord, http.MethodPost, f.base(number)+"/imports/"+sid+"/parse", map[string]any{
		"sheet": up.Sheets[0].Name, "header_row": d.HeaderRow, "columns": d.Columns,
	})
	resp.want(f.t, http.StatusOK)
	var out services.QAImportResponse
	resp.data(f.t, &out)
	return out
}

func qaRowByLocator(t *testing.T, rows []repository.QAImportRow, locator string) repository.QAImportRow {
	t.Helper()
	for _, r := range rows {
		if r.Locator == locator {
			return r
		}
	}
	t.Fatalf("строки %s нет среди %d", locator, len(rows))
	return repository.QAImportRow{}
}

func (f *qaFixture) confirm(sid string, rows []repository.QAImportRow, number string) repository.QAConfirmResult {
	f.t.Helper()
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	resp := f.do(f.coord, http.MethodPost, f.base(number)+"/imports/"+sid+"/confirm", map[string]any{"row_ids": ids})
	resp.want(f.t, http.StatusOK)
	var out repository.QAConfirmResult
	resp.data(f.t, &out)
	return out
}

func TestTenderQAIntegration_ImportXlsxScenario(t *testing.T) {
	f := newQAFixture(t)
	texts := map[string]string{
		"q1": "Уточните марку бетона фундаментной плиты", "q2": "Укажите толщину утеплителя кровли",
		"q3": "Подтвердите класс арматуры колонн", "q4": "Требуется ли огнезащита стальных балок",
		"q5": "Предусмотрена ли гидроизоляция приямков",
	}
	q := map[string]repository.QAQuestionItem{}
	var ids []string
	for _, k := range []string{"q1", "q2", "q3", "q4", "q5"} {
		q[k] = f.readyQuestion(f.number, texts[k], nil)
		ids = append(ids, q[k].ID)
	}
	// Картинка вопроса q1 уходит в форму (колонка «Вопрос») и не должна вернуться как картинка ответа.
	f.upload(f.coord, f.number, "question", q["q1"].ID, "схема.png", qaTestPNG(t, color.RGBA{R: 200, A: 255}), true).want(t, http.StatusCreated)
	pkg := f.mustPackage(f.number, ids, false, true)
	f.sendPackage(f.number, pkg).want(t, http.StatusOK)
	ext := map[string]string{}
	for i, k := range []string{"q1", "q2", "q3", "q4", "q5"} {
		ext[k] = pkg.Items[i].ExternalID
	}
	// Пакет другого тендера: его ID строки недостижим.
	fq := f.readyQuestion(f.otherNum, "Сколько лифтов в секции", nil)
	fpkg := f.mustPackage(f.otherNum, []string{fq.ID}, false, false)

	form := f.packageFile(f.coord, f.number, pkg.ID).Body.Bytes()
	reply := qaReplyFile(t, form, []qaFormRow{
		{"2", "", texts["q2"], "", "", ext["q2"]},                              // R6: пустой ответ (+ картинка вопроса q1 в колонке C)
		{"3", "", texts["q3"], "", "Ответ 3", ext["q3"]},                       // R7: переставлено, ID
		{"1", "", texts["q1"], "", "Ответ 1", ext["q1"]},                       // R8: переставлено, ID
		{"2", "", texts["q4"], "", "Ответ 4", ""},                              // R9: без ID, номер изменён на чужой
		{"1", "", "Чужой вопрос", "", "Чужой ответ", fpkg.Items[0].ExternalID}, // R10: ID другого тендера
		{"5", "", texts["q5"], "", "", ext["q5"]},                              // R11: только изображение в ответе
	}, "E11")

	resp := f.uploadXlsx(f.alice, f.number, "ответ.xlsx", reply)
	resp.want(t, http.StatusForbidden)
	resp = f.uploadXlsx(f.coord, f.number, "ответ.xlsx", reply)
	resp.want(t, http.StatusCreated)
	var up services.QAXlsxUpload
	resp.data(t, &up)
	if up.Duplicate || len(up.Sheets) != 1 || up.Sheets[0].Detected.HeaderRow != 5 || up.Sheets[0].Detected.Columns["answer"] != 4 ||
		up.DetectedPackageID == nil || *up.DetectedPackageID != pkg.ID || strings.Contains(resp.Body.String(), "file_content") {
		t.Fatalf("загрузка: %s", resp.Body.String())
	}
	sid := up.Source.ID
	f.uploadXlsx(f.coord, f.number, "x.xlsx", []byte("not an xlsx")).want(t, http.StatusUnprocessableEntity)

	parsed := f.parseDefault(f.number, sid, up)
	if len(parsed.Rows) != 6 || parsed.PackageNote != "" {
		t.Fatalf("строк %d, note=%q", len(parsed.Rows), parsed.PackageNote)
	}
	type want struct {
		result  string
		binding bool
		qid     string
	}
	for loc, w := range map[string]want{
		"Вопросы!R6":  {"empty", false, ""},
		"Вопросы!R7":  {"exact", true, q["q3"].ID},
		"Вопросы!R8":  {"exact", true, q["q1"].ID},
		"Вопросы!R9":  {"review", false, q["q2"].ID}, // пакет+№ 2 → вопрос q2, текст отличается
		"Вопросы!R10": {"error", false, ""},
		"Вопросы!R11": {"review", false, q["q5"].ID},
	} {
		row := qaRowByLocator(t, parsed.Rows, loc)
		if *row.MatchResult != w.result || row.BindingConfirmed != w.binding || row.Decision != "pending" {
			t.Errorf("%s: %s binding=%v (%s)", loc, *row.MatchResult, row.BindingConfirmed, *row.MatchReason)
		}
		if w.qid == "" && len(row.ProposedQuestionIDs) != 0 || w.qid != "" && (len(row.ProposedQuestionIDs) != 1 || row.ProposedQuestionIDs[0] != w.qid) {
			t.Errorf("%s: предложено %v", loc, row.ProposedQuestionIDs)
		}
	}
	img := qaRowByLocator(t, parsed.Rows, "Вопросы!R11")
	if *img.AnswerText != repository.QAImagePlaceholder || len(img.Images) != 1 {
		t.Errorf("строка с картинкой: %q, картинок %d", *img.AnswerText, len(img.Images))
	}
	if r6 := qaRowByLocator(t, parsed.Rows, "Вопросы!R6"); len(r6.Images) != 0 {
		t.Errorf("картинка из колонки вопроса не должна импортироваться")
	}
	if r10 := qaRowByLocator(t, parsed.Rows, "Вопросы!R10"); *r10.MatchReason != "ID строки не найден в этом тендере" {
		t.Errorf("R10: %s", *r10.MatchReason)
	}

	// Тот же файл ещё раз: тот же источник.
	resp = f.uploadXlsx(f.coord, f.number, "другое имя.xlsx", reply)
	resp.want(t, http.StatusOK)
	var dup services.QAXlsxUpload
	resp.data(t, &dup)
	if !dup.Duplicate || dup.Source.ID != sid {
		t.Fatalf("повтор файла: duplicate=%v source=%s", dup.Duplicate, dup.Source.ID)
	}

	// Подтверждение всех строк параллельно из двух горутин: взяты только точные, дублей нет.
	var wg sync.WaitGroup
	results := make(chan repository.QAConfirmResult, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- f.confirm(sid, parsed.Rows, f.number) }()
	}
	wg.Wait()
	close(results)
	created := 0
	for r := range results {
		created += r.Created
		if r.Merged != 0 {
			t.Errorf("merged=%d", r.Merged)
		}
	}
	if created != 2 || f.countAnswers(f.number) != 2 {
		t.Fatalf("создано %d ответов, в БД %d", created, f.countAnswers(f.number))
	}
	if f.questionStatus(f.number, q["q1"].ID) != "answered" || f.questionStatus(f.number, q["q3"].ID) != "answered" ||
		f.questionStatus(f.number, q["q2"].ID) != "sent" || f.questionStatus(f.number, q["q4"].ID) != "sent" {
		t.Fatal("статусы вопросов после подтверждения")
	}

	// Ручная привязка спорной строки; проверки PATCH.
	base := f.base(f.number) + "/imports/" + sid + "/rows/"
	r9, r10, r11 := qaRowByLocator(t, parsed.Rows, "Вопросы!R9"), qaRowByLocator(t, parsed.Rows, "Вопросы!R10"), img
	incoming := f.createQuestion(f.alice, f.number, "Вопрос заказчика к нам", map[string]any{"direction": "incoming"})
	f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{"question_ids": []string{fq.ID}}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{"question_ids": []string{incoming.ID}}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{"decision": "confirmed"}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{"answer_kind": "half"}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{}).want(t, http.StatusUnprocessableEntity)
	f.do(f.coord, http.MethodPatch, base+"00000000-0000-4000-8000-000000000009", map[string]any{"decision": "skipped"}).want(t, http.StatusNotFound)
	f.do(f.coord, http.MethodPatch, base+parsed.Rows[0].ID, map[string]any{"decision": "skipped"}).want(t, http.StatusOK)
	var patched repository.QAImportRow
	resp = f.do(f.coord, http.MethodPatch, base+r9.ID, map[string]any{"question_ids": []string{q["q4"].ID}, "answer_kind": "full"})
	resp.want(t, http.StatusOK)
	resp.data(t, &patched)
	if !patched.BindingConfirmed || !strings.Contains(*patched.MatchReason, "привязано вручную") || *patched.MatchResult != "review" {
		t.Fatalf("после привязки: %+v", patched)
	}
	f.do(f.coord, http.MethodPatch, base+r11.ID, map[string]any{"question_ids": []string{q["q5"].ID}}).want(t, http.StatusOK)
	f.do(f.coord, http.MethodPatch, base+r10.ID, map[string]any{"decision": "skipped"}).want(t, http.StatusOK)

	res := f.confirm(sid, parsed.Rows, f.number)
	if res.Created != 2 || f.countAnswers(f.number) != 4 {
		t.Fatalf("после привязки: %+v, ответов %d", res, f.countAnswers(f.number))
	}
	var card repository.QAQuestionCard
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/questions/"+q["q5"].ID, nil)
	resp.data(t, &card)
	if card.Status != "answered" || len(card.Answers) != 1 || len(card.Answers[0].Attachments) != 1 ||
		card.Answers[0].Text != repository.QAImagePlaceholder || card.Answers[0].VersionNo != 1 {
		t.Fatalf("карточка q5: %+v", card.Answers)
	}
	if card.Answers[0].Sources[0].Locator != "Вопросы!R11" || card.Answers[0].Sources[0].Kind != "xlsx" {
		t.Errorf("источник ответа: %+v", card.Answers[0].Sources)
	}
	var leftovers int
	f.scan(&leftovers, `SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1 AND owner_type = 'import_row'`, f.number)
	if leftovers != 0 {
		t.Errorf("осталось картинок строк: %d", leftovers)
	}

	// Источник завершён (пустая строка не в счёт); повторная загрузка и разбор ничего не дублируют.
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/imports/"+sid, nil)
	resp.want(t, http.StatusOK)
	var detail repository.QAImportDetail
	resp.data(t, &detail)
	if detail.Source.Status != "confirmed" || len(detail.Rows) != 6 || strings.Contains(resp.Body.String(), "file_content") {
		t.Fatalf("источник: статус %s, строк %d", detail.Source.Status, len(detail.Rows))
	}
	again := f.parseDefault(f.number, sid, up)
	res = f.confirm(sid, again.Rows, f.number)
	if res.Created != 0 || res.Merged != 0 || f.countAnswers(f.number) != 4 || len(again.Rows) != 6 {
		t.Fatalf("повторный разбор и подтверждение: %+v, ответов %d, строк %d", res, f.countAnswers(f.number), len(again.Rows))
	}
	var list []repository.QASource
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/imports", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &list)
	if len(list) != 1 || list[0].RowsTotal != 6 || list[0].RowsConfirmed != 4 {
		t.Fatalf("список источников: %+v", list)
	}
	f.do(f.coord, http.MethodGet, f.base(f.otherNum)+"/imports/"+sid, nil).want(t, http.StatusNotFound)
}
