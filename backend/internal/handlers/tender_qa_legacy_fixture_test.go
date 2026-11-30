package handlers

import (
	"bytes"
	"image/color"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Фикстуры переноса Google Sheets: книга по образцу 343/347 генерируется excelize, реальные файлы в репо не кладём.

// qaLegacyNames — фамилии ответственных, уникальные на тест (иначе «неоднозначен» от чужих учёток).
type qaLegacyNames struct {
	A string // единственная учётка «A Алексей Александрович» → привязка
	B string // две учётки «B Борис Борисович» → неоднозначно
	C string // нет учётки → имя остаётся текстом, без сверки
}

func qaITSurname(prefix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for _, c := range qaITRand() {
		if c >= '0' && c <= '9' {
			b.WriteRune('а' + (c - '0'))
		} else {
			b.WriteRune('к' + (c - 'a'))
		}
	}
	return b.String()
}

func newQALegacyNames() qaLegacyNames {
	return qaLegacyNames{A: qaITSurname("Ася"), B: qaITSurname("Бек"), C: qaITSurname("Вер")}
}

// qaLegacyOpts — варьируемые ячейки книги.
type qaLegacyOpts struct {
	Answer2 string // ответ на вопрос №2 листа «Вопросы»
	Text4   string // текст вопроса №4 (пусто — «Вопрос четыре»)
	Basis1  string // обоснование уточнения «ЭОМ, СС» №1 (пусто — «Согласно проекту ИОС1»)
}

func qaSetRow(t *testing.T, f *excelize.File, sheet string, row int, vals ...any) {
	t.Helper()
	for i, v := range vals {
		cell, _ := excelize.CoordinatesToCellName(i+1, row)
		var err error
		switch x := v.(type) {
		case string:
			if x == "" {
				continue
			}
			err = f.SetCellStr(sheet, cell, x)
		case int:
			err = f.SetCellInt(sheet, cell, int64(x))
		default:
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func qaMergeHeader(t *testing.T, f *excelize.File, sheet string, cols int) {
	t.Helper()
	for c := 1; c <= cols; c++ {
		name, _ := excelize.ColumnNumberToName(c)
		if err := f.MergeCell(sheet, name+"4", name+"5"); err != nil {
			t.Fatal(err)
		}
	}
}

func qaNewSheet(t *testing.T, f *excelize.File, name string) string {
	t.Helper()
	if _, err := f.NewSheet(name); err != nil {
		t.Fatal(err)
	}
	return name
}

// qaLegacyWorkbook — книга: «Вопросы» (группы «Направлено»/«Будет направлено», 2 строки без №, картинки в колонках
// вопроса и ответа), «Допвопросы» с «Основанием» (incoming по имени листа), «Вопросы Заказчика», уточнения
// tz_edit (как 343), calc_check (как 347), СТУ/ТУ и неизвестный лист.
// Ожидаемо: Вопросы 6 (ответов 2), Допвопросы 1 (1), Вопросы Заказчика 2 (1), уточнений 4+5+1.
func qaLegacyWorkbook(t *testing.T, n qaLegacyNames, o qaLegacyOpts) []byte {
	t.Helper()
	if o.Text4 == "" {
		o.Text4 = "Вопрос четыре"
	}
	if o.Basis1 == "" {
		o.Basis1 = "Согласно проекту ИОС1"
	}
	f := excelize.NewFile()
	a, b, c := n.A+" А.А.", n.B+" Б.Б.", n.C+" В.В."

	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	qaSetRow(t, f, sh, 1, "Вопросы по тендеру на выполнение комплекса работ")
	_ = f.MergeCell(sh, "A1", "H3")
	qaSetRow(t, f, sh, 4, "№", "Ответственный", "Дата", "Дата получения ответа", "Раздел, шифр, лист",
		"Вопросы участника тендера", "Ответ Заказчика", "Принятые решения СУ-10")
	qaMergeHeader(t, f, sh, 8)
	qaSetRow(t, f, sh, 6, 1, 2, 3, 4, 5, 6, 7, 8)
	qaSetRow(t, f, sh, 7, 1, "", "", "", "", "Направлено 19.11.2026")
	qaSetRow(t, f, sh, 8, 1, a, "", "", "Разрешение", "Просим предоставить разрешение", "не получено", "Принято к сведению")
	qaSetRow(t, f, sh, 9, 2, a, 46344, "20.11.2026", "Монолит", "Вопрос два", o.Answer2, "Не учтено в объёме")
	qaSetRow(t, f, sh, 10, 3, b, 46345, "", "Монолит", "Вопрос три без ответа")
	qaSetRow(t, f, sh, 11, "", "", "", "", "", "(продолжение вопроса три)")
	qaSetRow(t, f, sh, 12, 1, "", "", "", "", "Будет направлено ")
	qaSetRow(t, f, sh, 13, 4, c, 46350, "", "Металл", o.Text4)
	qaSetRow(t, f, sh, 14, "", c, 46350, "", "Металл", "Вопрос без номера А", "", "Вес учтён")
	qaSetRow(t, f, sh, 15, "", c, 46350, "", "Металл", "Вопрос без номера Б")
	qaSetRow(t, f, sh, 16, 5)
	for cell, col := range map[string]color.RGBA{"F14": {R: 200, A: 255}, "G9": {B: 200, A: 255}} {
		err := f.AddPictureFromBytes(sh, cell, &excelize.Picture{
			Extension: ".png", File: qaTestPNG(t, col), Format: &excelize.GraphicOptions{Positioning: "oneCell"},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	dateStyle, _ := f.NewStyle(&excelize.Style{CustomNumFmt: func() *string { s := "dd.mm.yyyy"; return &s }()})
	_ = f.SetCellInt(sh, "C8", 46344)
	_ = f.SetCellStyle(sh, "C8", "C8", dateStyle)

	sh = qaNewSheet(t, f, "Допвопросы")
	qaSetRow(t, f, sh, 4, "№", "Ответственный", "Дата", "Раздел, шифр, лист", "Основание", "Вопросы участника тендера",
		"Ответ Заказчика", "Принятые решения СУ-10")
	qaMergeHeader(t, f, sh, 8)
	qaSetRow(t, f, sh, 6, 1, 2, 3, 5, 6, 7, 8)
	qaSetRow(t, f, sh, 7, 1)
	qaSetRow(t, f, sh, 8, 1, a, "", "ЭОМ", "ТЗ п. 5", "Вопрос допа", "Ответ допа")

	sh = qaNewSheet(t, f, "Вопросы Заказчика")
	qaSetRow(t, f, sh, 1, "№", "Вопросы Заказчика", "Ответ СУ-10")
	qaSetRow(t, f, sh, 2, 1, "Просим подтвердить сроки", "Подтверждаем")
	qaSetRow(t, f, sh, 3, 2, "Уточните объём", "")

	sh = qaNewSheet(t, f, "ЭОМ, СС")
	qaSetRow(t, f, sh, 1, "№ п/п", "Наименование приложения, номер пункта", "Наименование по ТЗ", "Редакция СУ-10",
		"Обоснование (документ, пункт)", "Ответственный", "Ценообразование (комментарий)", "Условные обозначения")
	qaSetRow(t, f, sh, 2, 1, "ТЗ РД, п. 5.2.1.1", "Кабельными линиями", "Изложить: шинопроводом", o.Basis1, a, "Влияние: высокое", "есть в ТЗ, нет в ПД")
	qaSetRow(t, f, sh, 3, 2, "ТЗ РД, п. 5.2.1.9")
	qaSetRow(t, f, sh, 4, "", "ТЗ РД, п. 5.3", "Без номера", "Исключить")
	qaSetRow(t, f, sh, 5, 2, "ТЗ РД, п. 5.4", "Повтор номера", "Изложить иначе")
	qaSetRow(t, f, sh, 6, 9)

	sh = qaNewSheet(t, f, "Общестрой")
	qaSetRow(t, f, sh, 1, "№ п/п", "Наименование работ (учесть/проверить)", "Обоснование (документ, пункт)", "Ответственный", "Статус выполнения")
	for r := 2; r <= 4; r++ {
		qaSetRow(t, f, sh, r, r-1)
	}
	qaSetRow(t, f, sh, 5, 4, "Учесть кабельную линию", "ПД п. 3", c, "Выполнено, проверил Иванов")
	qaSetRow(t, f, sh, 6, 5, "Работа 2", "", "", "Не выполнено")
	qaSetRow(t, f, sh, 7, 6, "Работа 3", "", "", "в работе")
	qaSetRow(t, f, sh, 8, 7, "Работа 4", "", "", "не требуется")
	qaSetRow(t, f, sh, 9, 8, "Работа 5")

	sh = qaNewSheet(t, f, "Несоответствия СТУТУ")
	qaSetRow(t, f, sh, 1, "№ п/п", "Раздел", "Требования согласно СТУ/ТУ", "Обоснование (документ, пункт)", "Комментарий")
	qaSetRow(t, f, sh, 2, 1, "ЭОМ", "Требование Х", "Обоснование Х", "Комментарий Х")
	qaSetRow(t, f, sh, 3, 2)

	sh = qaNewSheet(t, f, "Прочее")
	qaSetRow(t, f, sh, 1, "Что-то", "совсем другое")
	qaSetRow(t, f, sh, 2, 1, "данные")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = f.Close()
	return buf.Bytes()
}

// legacyPost отправляет multipart: файл и (если задан) поле options с JSON.
func (f *qaFixture) legacyPost(user, number, endpoint string, file []byte, options string) qaResp {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "347. Лот 30.xlsx")
	_, _ = fw.Write(file)
	if options != "" {
		_ = mw.WriteField("options", options)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, f.base(number)+"/legacy/"+endpoint, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return qaResp{rec}
}

// qaLegacyUsers создаёт учётки ответственных: одна для A (отключённая, без страниц — бывший сотрудник,
// всё равно привязывается), две одинаковые для B.
func (f *qaFixture) qaLegacyUsers(n qaLegacyNames) (a string) {
	a = f.newUser("engineer", n.A+" Алексей Александрович", `[]`)
	f.exec(`UPDATE public.users SET access_enabled = false WHERE id = $1::uuid`, a)
	f.newUser("engineer", n.B+" Борис Борисович", `["/tenders"]`)
	f.newUser("engineer", n.B+" Борис Борисович", `["/tenders"]`)
	return a
}

// count возвращает число строк по SQL с параметром $1 = номер тендера.
func (f *qaFixture) count(sql, number string) int {
	f.t.Helper()
	var n int
	f.scan(&n, sql, number)
	return n
}

// qaLegacyTables — счётчики таблиц по тендеру: «preview ничего не пишет».
var qaLegacyTables = []string{
	`SELECT count(*) FROM public.tender_qa_questions WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_question_versions v JOIN public.tender_qa_questions q ON q.id = v.question_id WHERE q.tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_packages WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_package_items i JOIN public.tender_qa_packages p ON p.id = i.package_id WHERE p.tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_answers WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_answer_questions aq JOIN public.tender_qa_answers a ON a.id = aq.answer_id WHERE a.tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_answer_sources s JOIN public.tender_qa_answers a ON a.id = s.answer_id WHERE a.tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_sources WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1`,
	`SELECT count(*) FROM public.tender_qa_audit WHERE tender_number = $1`,
}

func (f *qaFixture) tableCounts(number string) []int {
	f.t.Helper()
	out := make([]int, len(qaLegacyTables))
	for i, q := range qaLegacyTables {
		out[i] = f.count(q, number)
	}
	return out
}
