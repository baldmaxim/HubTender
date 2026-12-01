package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/su10/hubtender/backend/internal/repository"
)

func TestTenderQAIntegration_PackageLifecycle(t *testing.T) {
	f := newQAFixture(t)
	q1 := f.readyQuestion(f.number, "Уточните марку бетона фундаментной плиты", map[string]any{"section": "КР", "doc_cipher": "ШИФР-1", "external_note": "Пояснение для заказчика"})
	q2 := f.readyQuestion(f.number, "Укажите толщину утеплителя кровли", nil)
	draft := f.createQuestion(f.alice, f.number, "Черновик тоже уходит в пакет", nil)
	incoming := f.createQuestion(f.alice, f.number, "Вопрос заказчика", map[string]any{"direction": "incoming"})
	withdrawn := f.createQuestion(f.alice, f.number, "Снятый вопрос", nil)
	f.action(f.coord, f.number, withdrawn.ID, "withdraw", "не нужен", withdrawn.RowVersion).want(t, http.StatusOK)

	// Кандидаты: outgoing в draft/review/ready, по порядку номеров.
	var cands []repository.QAQuestionItem
	resp := f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/candidates", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &cands)
	if len(cands) != 3 || cands[0].ID != q1.ID || cands[1].ID != q2.ID || cands[2].ID != draft.ID {
		t.Fatalf("кандидаты: %+v", cands)
	}

	// Снятый вопрос, вопрос заказчика, чужой тендер и пустой список — 422.
	f.formPackage(f.coord, f.number, []string{withdrawn.ID}, false, false).want(t, http.StatusUnprocessableEntity)
	f.formPackage(f.coord, f.number, []string{incoming.ID}, false, false).want(t, http.StatusUnprocessableEntity)
	foreign := f.readyQuestion(f.otherNum, "Вопрос другого тендера", nil)
	f.formPackage(f.coord, f.number, []string{foreign.ID}, false, false).want(t, http.StatusUnprocessableEntity)
	f.formPackage(f.coord, f.number, []string{}, false, false).want(t, http.StatusUnprocessableEntity)

	// Формирование: порядок на форме = порядок question_ids.
	pkg := f.mustPackage(f.number, []string{q2.ID, q1.ID, draft.ID}, true, false)
	if pkg.Status != "formed" || pkg.Number != 1 || !regexp.MustCompile(`^TH-P-[A-Z0-9]{8}$`).MatchString(pkg.PublicID) ||
		len(pkg.Items) != 3 || pkg.Items[0].QuestionID != q2.ID || pkg.Items[0].FormNo != 1 || pkg.Items[1].FormNo != 2 {
		t.Fatalf("пакет: %+v", pkg)
	}
	if !regexp.MustCompile(`^TH-[A-Z2-7]{8}$`).MatchString(pkg.Items[0].ExternalID) || pkg.Items[1].NoteSnapshot == nil {
		t.Fatalf("строки пакета: %+v", pkg.Items)
	}
	if pkg.FileName == nil || *pkg.FileName != f.number+" Вопросы пакет 1.xlsx" || !pkg.HasFile {
		t.Fatalf("имя файла: %v", pkg.FileName)
	}

	// Файл: повторные скачивания дают идентичные байты, ETag = sha256, filename* по RFC 5987.
	r1 := f.packageFile(f.coord, f.number, pkg.ID)
	r1.want(t, http.StatusOK)
	r2 := f.packageFile(f.coord, f.number, pkg.ID)
	r2.want(t, http.StatusOK)
	sum := sha256.Sum256(r1.Body.Bytes())
	if !bytes.Equal(r1.Body.Bytes(), r2.Body.Bytes()) || hex.EncodeToString(sum[:]) != *pkg.FileSHA256 ||
		r1.Header().Get("ETag") != `"`+*pkg.FileSHA256+`"` {
		t.Fatal("файл пакета меняется между скачиваниями")
	}
	if cd := r1.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") {
		t.Fatalf("Content-Disposition: %s", cd)
	}
	xf, err := excelize.OpenReader(bytes.NewReader(r1.Body.Bytes()))
	if err != nil {
		t.Fatalf("файл не открывается: %v", err)
	}
	if a3, _ := xf.GetCellValue("Вопросы", "A3"); !strings.Contains(a3, pkg.PublicID) {
		t.Errorf("A3 без ID пакета: %s", a3)
	}
	if id, _ := xf.GetCellValue("Вопросы", "F6"); id != pkg.Items[0].ExternalID {
		t.Errorf("F6=%s", id)
	}
	_ = xf.Close()
	req := f.doWithHeader(f.coord, f.base(f.number)+"/packages/"+pkg.ID+"/file", "If-None-Match", `"`+*pkg.FileSHA256+`"`)
	req.want(t, http.StatusNotModified)

	// Вопросы в живом пакете: кандидатов нет, повторное формирование — 409 с номером вопроса и пакета.
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/candidates", nil)
	resp.data(t, &cands)
	if len(cands) != 0 {
		t.Fatalf("кандидаты после формирования: %d", len(cands))
	}
	resp = f.formPackage(f.coord, f.number, []string{q1.ID}, false, false)
	resp.want(t, http.StatusConflict)
	if c := resp.code(t); c != "QA_PACKAGE_CONFLICT" || !strings.Contains(resp.Body.String(), "уже в пакете №1") {
		t.Fatalf("конфликт: %s %s", c, resp.Body.String())
	}

	// Отправка: устаревший row_version — 409 QA_CONFLICT с current; затем успех, вопросы draft/ready → sent.
	resp = f.do(f.coord, http.MethodPost, f.base(f.number)+"/packages/"+pkg.ID+"/send", map[string]any{"row_version": pkg.RowVersion + 5})
	resp.want(t, http.StatusConflict)
	if resp.code(t) != "QA_CONFLICT" || !strings.Contains(resp.Body.String(), `"current"`) {
		t.Fatalf("нет current: %s", resp.Body.String())
	}
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/packages/"+pkg.ID+"/send", map[string]any{}).want(t, http.StatusUnprocessableEntity)
	resp = f.sendPackage(f.number, pkg)
	resp.want(t, http.StatusOK)
	var sent repository.QAPackage
	resp.data(t, &sent)
	if sent.Status != "sent" || sent.SentDate == nil || *sent.SentDate != "2026-11-20" || sent.OutgoingRef == nil || sent.RowVersion != pkg.RowVersion+1 {
		t.Fatalf("после отправки: %+v", sent)
	}
	if f.questionStatus(f.number, q1.ID) != "sent" || f.questionStatus(f.number, q2.ID) != "sent" ||
		f.questionStatus(f.number, draft.ID) != "sent" {
		t.Fatal("вопросы пакета не стали sent")
	}
	if f.questionStatus(f.number, withdrawn.ID) != "withdrawn" {
		t.Fatal("снятый вопрос не должен меняться")
	}
	f.sendPackage(f.number, sent).want(t, http.StatusConflict)
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/packages/"+sent.ID+"/cancel",
		map[string]any{"row_version": sent.RowVersion, "reason": "ошибка"}).want(t, http.StatusConflict)

	// Новый готовый вопрос — единственный кандидат следующего пакета; отмена возвращает вопросы в кандидаты.
	q3 := f.readyQuestion(f.number, "Подтвердите класс арматуры колонн", nil)
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/candidates", nil)
	resp.data(t, &cands)
	if len(cands) != 1 || cands[0].ID != q3.ID {
		t.Fatalf("кандидаты после отправки: %+v", cands)
	}
	p2 := f.mustPackage(f.number, []string{q3.ID}, false, false)
	if p2.Number != 2 {
		t.Fatalf("номер второго пакета: %d", p2.Number)
	}
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/packages/"+p2.ID+"/cancel",
		map[string]any{"row_version": p2.RowVersion}).want(t, http.StatusUnprocessableEntity)
	resp = f.do(f.coord, http.MethodPost, f.base(f.number)+"/packages/"+p2.ID+"/cancel",
		map[string]any{"row_version": p2.RowVersion, "reason": "Передумали"})
	resp.want(t, http.StatusOK)
	var cancelled repository.QAPackage
	resp.data(t, &cancelled)
	if cancelled.Status != "cancelled" || cancelled.CancelReason == nil || cancelled.Items[0].Active {
		t.Fatalf("отмена: %+v", cancelled)
	}
	if f.questionStatus(f.number, q3.ID) != "ready" {
		t.Fatal("вопрос отменённого пакета должен остаться ready")
	}
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/candidates", nil)
	resp.data(t, &cands)
	if len(cands) != 1 || cands[0].ID != q3.ID {
		t.Fatalf("кандидаты после отмены: %+v", cands)
	}
	p3 := f.mustPackage(f.number, []string{q3.ID}, false, false) // вопрос снова формируется
	if p3.Number != 3 {
		t.Fatalf("номер третьего пакета: %d", p3.Number)
	}

	// Список и карточка пакета; журнал.
	var list []repository.QAPackage
	resp = f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &list)
	if len(list) != 3 || list[0].ItemsCount != 3 || strings.Contains(resp.Body.String(), "file_content") {
		t.Fatalf("список пакетов: %d", len(list))
	}
	f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/"+f.v1, nil).want(t, http.StatusNotFound)
	f.do(f.coord, http.MethodGet, f.base(f.otherNum)+"/packages/"+p3.ID, nil).want(t, http.StatusNotFound)
	for _, action := range []string{"package.form", "package.download", "package.send", "package.cancel"} {
		var n int
		f.scan(&n, `SELECT count(*) FROM public.tender_qa_audit WHERE tender_number = $1 AND action = $2`, f.number, action)
		if n == 0 {
			t.Errorf("нет записи журнала %s", action)
		}
	}
}

func TestTenderQAIntegration_PackageCandidatesByStatus(t *testing.T) {
	f := newQAFixture(t)
	draft := f.createQuestion(f.alice, f.number, "Черновик", nil)
	review := f.createQuestion(f.alice, f.number, "На проверке", map[string]any{"submit": true})
	ready := f.readyQuestion(f.number, "Готов", nil)
	var others []repository.QAQuestionItem
	for _, st := range []string{"sent", "partial", "answered", "closed", "withdrawn"} {
		q := f.createQuestion(f.alice, f.number, "Вопрос "+st, nil)
		f.exec(`UPDATE public.tender_qa_questions SET status = $2 WHERE id = $1::uuid`, q.ID, st)
		others = append(others, q)
	}
	incoming := f.createQuestion(f.alice, f.number, "Вопрос заказчика", map[string]any{"direction": "incoming"})

	var cands []repository.QAQuestionItem
	resp := f.do(f.coord, http.MethodGet, f.base(f.number)+"/packages/candidates", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &cands)
	if len(cands) != 3 || cands[0].ID != draft.ID || cands[1].ID != review.ID || cands[2].ID != ready.ID {
		t.Fatalf("кандидаты: %+v", cands)
	}
	for _, q := range append(others, incoming) {
		resp := f.formPackage(f.coord, f.number, []string{q.ID}, false, false)
		resp.want(t, http.StatusUnprocessableEntity)
	}
	if !strings.Contains(f.formPackage(f.coord, f.number, []string{others[0].ID}, false, false).Body.String(), "уже отправлен или закрыт") {
		t.Fatal("нет сообщения «уже отправлен или закрыт»")
	}
	f.mustPackage(f.number, []string{draft.ID, review.ID, ready.ID}, false, false)
}

func TestTenderQAIntegration_PackageConcurrentFormOneWins(t *testing.T) {
	f := newQAFixture(t)
	q := f.readyQuestion(f.number, "Общий вопрос двух пакетов", nil)
	var wg sync.WaitGroup
	codes := make(chan int, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- f.formPackage(f.coord, f.number, []string{q.ID}, false, false).Code
		}()
	}
	wg.Wait()
	close(codes)
	created, conflicts := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("неожиданный статус %d", c)
		}
	}
	if created != 1 || conflicts != 3 {
		t.Fatalf("создано %d, конфликтов %d", created, conflicts)
	}
	var live int
	f.scan(&live, `SELECT count(*) FROM public.tender_qa_package_items i JOIN public.tender_qa_packages p ON p.id = i.package_id
		WHERE p.tender_number = $1 AND i.active`, f.number)
	if live != 1 {
		t.Fatalf("живых строк пакета: %d", live)
	}
}

func TestTenderQAIntegration_PackageImagesAndRequisites(t *testing.T) {
	f := newQAFixture(t)
	f.exec(`INSERT INTO public.tender_registry (title, client_name, tender_number, object_address, sort_order)
		VALUES ('ЖК Реестровый', 'Заказчик Реестра', $1, 'г. Москва, ул. Тестовая', 1)`, f.number)
	q := f.readyQuestion(f.number, "Вопрос с картинкой", nil)
	resp := f.upload(f.coord, f.number, "question", q.ID, "схема.png", qaTestPNG(t, color.RGBA{R: 200, A: 255}), true)
	resp.want(t, http.StatusCreated)
	f.upload(f.coord, f.number, "question", q.ID, "внутреннее.png", qaTestPNG(t, color.RGBA{G: 200, A: 255}), false).want(t, http.StatusCreated)

	pkg := f.mustPackage(f.number, []string{q.ID}, false, true)
	file := f.packageFile(f.coord, f.number, pkg.ID)
	xf, err := excelize.OpenReader(bytes.NewReader(file.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer xf.Close()
	cells, _ := xf.GetPictureCells("Вопросы")
	if len(cells) != 1 {
		t.Fatalf("в форму должна попасть одна внешняя картинка, найдено %v", cells)
	}
	if a2, _ := xf.GetCellValue("Вопросы", "A2"); a2 != "Объект: ЖК Реестровый, адрес: г. Москва, ул. Тестовая" {
		t.Errorf("A2=%q", a2)
	}
	if a3, _ := xf.GetCellValue("Вопросы", "A3"); !strings.Contains(a3, "Заказчик: Заказчик Реестра.") {
		t.Errorf("A3=%q", a3)
	}
}

func TestTenderQAIntegration_PackagesAndImportsCoordinatorOnly(t *testing.T) {
	f := newQAFixture(t)
	q := f.readyQuestion(f.number, "Любой вопрос", nil)
	pkg := f.mustPackage(f.number, []string{q.ID}, false, false)
	base := f.base(f.number)
	id := "00000000-0000-4000-8000-000000000001"
	cases := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/packages", nil},
		{http.MethodGet, "/packages/candidates", nil},
		{http.MethodPost, "/packages", map[string]any{"question_ids": []string{q.ID}}},
		{http.MethodGet, "/packages/" + pkg.ID, nil},
		{http.MethodGet, "/packages/" + pkg.ID + "/file", nil},
		{http.MethodPost, "/packages/" + pkg.ID + "/send", map[string]any{"row_version": 1}},
		{http.MethodPost, "/packages/" + pkg.ID + "/cancel", map[string]any{"row_version": 1, "reason": "x"}},
		{http.MethodPost, "/imports/xlsx", nil},
		{http.MethodPost, "/imports/email", map[string]any{"text": "Ответ"}},
		{http.MethodGet, "/imports", nil},
		{http.MethodGet, "/imports/" + id, nil},
		{http.MethodPost, "/imports/" + id + "/parse", map[string]any{}},
		{http.MethodPatch, "/imports/" + id + "/rows/" + id, map[string]any{"decision": "skipped"}},
		{http.MethodPost, "/imports/" + id + "/confirm", map[string]any{"row_ids": []string{id}}},
	}
	for _, user := range []string{f.alice, f.bob, f.nobody} {
		for _, c := range cases {
			resp := f.do(user, c.method, base+c.path, c.body)
			resp.want(t, http.StatusForbidden)
			if resp.code(t) != "QA_FORBIDDEN" {
				t.Fatalf("%s %s: %s", c.method, c.path, resp.Body.String())
			}
		}
	}
	// Координатор тот же запрос видит.
	f.do(f.coord, http.MethodGet, base+"/packages", nil).want(t, http.StatusOK)
}
