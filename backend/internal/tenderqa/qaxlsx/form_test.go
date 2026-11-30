package qaxlsx

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

func sampleForm(t *testing.T) FormInput {
	t.Helper()
	return FormInput{
		Title: "ЖК «Знаки», корпус 1", ObjectAddress: "г. Москва, ул. Тестовая, 1", ClientName: "ООО «Заказчик»",
		TenderNumber: "347", PackageNumber: 2, PackageDate: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		PackagePublicID: "TH-P-ABCD2345",
		Rows: []FormRow{
			{FormNo: 1, ExternalID: "TH-AAAA2222", Ref: "Монолит, ПД-1, лист 5", Text: "Просим уточнить класс бетона", Basis: "ТЗ п. 4.1", Note: "Внутренняя справка"},
			{FormNo: 2, ExternalID: "TH-BBBB3333", Ref: "", Text: "=HYPERLINK(\"http://evil\",\"x\")", Basis: "+1+1"},
			{FormNo: 3, ExternalID: "TH-CCCC4444", Ref: "-2+3", Text: "@SUM(A1:A2)", Basis: "-cmd|' /C calc'!A0"},
		},
	}
}

func TestBuildCustomerFormLayout(t *testing.T) {
	data, err := BuildCustomerForm(sampleForm(t))
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := f.GetSheetList(); len(got) != 1 || got[0] != "Вопросы" {
		t.Fatalf("листы: %v", got)
	}
	get := func(c string) string { v, _ := f.GetCellValue("Вопросы", c); return v }

	if get("A1") != "Вопросы участника тендера (ООО «СУ-10»)" {
		t.Errorf("A1 = %q", get("A1"))
	}
	if get("A2") != "Объект: ЖК «Знаки», корпус 1, адрес: г. Москва, ул. Тестовая, 1" {
		t.Errorf("A2 = %q", get("A2"))
	}
	if get("A3") != "Заказчик: ООО «Заказчик». Тендер № 347. Пакет вопросов № 2 от 19.11.2026. ID пакета: TH-P-ABCD2345" {
		t.Errorf("A3 = %q", get("A3"))
	}
	wantHeader := []string{"№", "Раздел, шифр, лист", "Вопрос", "Основание", "Ответ заказчика", "ID строки (не изменять)"}
	for i, h := range wantHeader {
		cell, _ := excelize.CoordinatesToCellName(i+1, 5)
		if get(cell) != h {
			t.Errorf("%s = %q, want %q", cell, get(cell), h)
		}
	}
	if get("A6") != "1" || get("C6") != "Просим уточнить класс бетона" || get("F6") != "TH-AAAA2222" || get("E6") != "" {
		t.Errorf("строка 6: %q %q %q %q", get("A6"), get("C6"), get("F6"), get("E6"))
	}
	if strings.Contains(get("C6"), "Пояснение") || strings.Contains(get("C6"), "Внутренняя") {
		t.Error("пояснение без IncludeNotes не выгружается")
	}

	// Ширины колонок.
	for col, want := range map[string]float64{"A": 6, "B": 28, "C": 70, "D": 30, "E": 60, "F": 18} {
		if w, _ := f.GetColWidth("Вопросы", col); w < want-0.5 || w > want+0.5 {
			t.Errorf("ширина %s = %v, want %v", col, w, want)
		}
	}
	// Закрепление шапки.
	panes, err := f.GetPanes("Вопросы")
	if err != nil || !panes.Freeze || panes.YSplit != 5 {
		t.Errorf("панели: %+v, %v", panes, err)
	}
	// Заливка колонки ответа отличается от соседней, шапка жирная.
	styleOf := func(c string) *excelize.Style {
		id, _ := f.GetCellStyle("Вопросы", c)
		st, err := f.GetStyle(id)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	fe, fc := styleOf("E6").Fill, styleOf("C6").Fill
	if len(fe.Color) == 0 || (len(fc.Color) > 0 && fe.Color[0] == fc.Color[0]) {
		t.Errorf("колонка ответа должна быть залита: %+v vs %+v", fe, fc)
	}
	if st := styleOf("A5"); st.Font == nil || !st.Font.Bold || len(st.Border) == 0 {
		t.Errorf("шапка: жирный шрифт и рамка: %+v", st)
	}
	if st := styleOf("C6"); st.Alignment == nil || !st.Alignment.WrapText {
		t.Errorf("перенос текста: %+v", st.Alignment)
	}
}

func TestBuildCustomerFormNoFormulas(t *testing.T) {
	data, err := BuildCustomerForm(sampleForm(t))
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("Вопросы")
	for r := range rows {
		for c := range rows[r] {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			if fm, _ := f.GetCellFormula("Вопросы", cell); fm != "" {
				t.Errorf("%s: формула %q", cell, fm)
			}
			ct, _ := f.GetCellType("Вопросы", cell)
			if ct == excelize.CellTypeFormula {
				t.Errorf("%s: тип формула", cell)
			}
		}
	}
	// Значения «опасных» строк — ровно как введены, без апострофа.
	want := map[string]string{
		"C7": "=HYPERLINK(\"http://evil\",\"x\")", "D7": "+1+1",
		"B8": "-2+3", "C8": "@SUM(A1:A2)", "D8": "-cmd|' /C calc'!A0",
	}
	for cell, w := range want {
		if got, _ := f.GetCellValue("Вопросы", cell); got != w {
			t.Errorf("%s = %q, want %q", cell, got, w)
		}
		if ct, _ := f.GetCellType("Вопросы", cell); ct == excelize.CellTypeFormula {
			t.Errorf("%s не должна быть формулой", cell)
		}
	}
}

func TestBuildCustomerFormNotesCleanAndTruncate(t *testing.T) {
	in := sampleForm(t)
	in.IncludeNotes = true
	in.Title = "Объект\x00\x07 с мусором"
	long := strings.Repeat("Я", 31990)
	in.Rows = []FormRow{
		{FormNo: 1, ExternalID: "TH-AAAA2222", Text: "Текст\x01 с\tтабом\r\nи переводом", Note: "для заказчика"},
		{FormNo: 2, ExternalID: "TH-BBBB3333", Text: long, Note: strings.Repeat("Ы", 100)},
	}
	data, err := BuildCustomerForm(in)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	defer f.Close()
	if v, _ := f.GetCellValue("Вопросы", "C6"); v != "Текст с\tтабом\nи переводом\nПояснение: для заказчика" {
		t.Errorf("C6 = %q", v)
	}
	if v, _ := f.GetCellValue("Вопросы", "A2"); v != "Объект: Объект с мусором, адрес: г. Москва, ул. Тестовая, 1" {
		t.Errorf("A2 = %q", v)
	}
	v, _ := f.GetCellValue("Вопросы", "C7")
	if n := utf8.RuneCountInString(v); n != MaxCellRunes {
		t.Errorf("длина после обрезки = %d, want %d", n, MaxCellRunes)
	}
}

func TestBuildCustomerFormPictures(t *testing.T) {
	in := sampleForm(t)
	in.Rows = []FormRow{{
		FormNo: 1, ExternalID: "TH-AAAA2222", Text: "Смотрите схему",
		Images: []FormImage{
			{Name: "схема.png", Data: testPNG(t, 200, 100), Ext: "png"},
			{Name: "фото.JPG", Data: []byte("битый jpeg"), Ext: ".jpg"},
			{Name: "чертёж.dwg", Data: []byte("dwg"), Ext: "dwg"},
		},
	}}
	data, err := BuildCustomerForm(in)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	defer f.Close()
	cells, _ := f.GetPictureCells("Вопросы")
	if len(cells) != 1 || cells[0] != "C6" {
		t.Fatalf("картинки: %v", cells)
	}
	v, _ := f.GetCellValue("Вопросы", "C6")
	if !strings.Contains(v, "Вложение: фото.JPG") || !strings.Contains(v, "Вложение: чертёж.dwg") || strings.Contains(v, "схема.png") {
		t.Errorf("C6 = %q", v)
	}
	if h, _ := f.GetRowHeight("Вопросы", 6); h <= 30 {
		t.Errorf("высота строки с картинкой не увеличена: %v", h)
	}
}

// Round-trip: форма → OpenWorkbook → автоопределение → ReadAnswerRows.
func TestFormRoundTrip(t *testing.T) {
	data, err := BuildCustomerForm(sampleForm(t))
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenWorkbook(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if got := w.DetectPackagePublicID(); got != "TH-P-ABCD2345" {
		t.Errorf("ID пакета = %q", got)
	}
	prev := w.SheetsPreview()
	if len(prev) != 1 || len(prev[0].Rows) != 8 {
		t.Fatalf("предпросмотр: %+v", prev)
	}
	d := prev[0].Detected
	wantCols := map[string]int{ColFormNo: 0, ColRef: 1, ColQuestion: 2, ColAnswer: 4, ColExternalID: 5}
	if d.HeaderRow != 5 {
		t.Fatalf("HeaderRow = %d", d.HeaderRow)
	}
	for k, v := range wantCols {
		if d.Columns[k] != v {
			t.Errorf("колонка %s = %d, want %d", k, d.Columns[k], v)
		}
	}
	rows, err := w.ReadAnswerRows(prev[0].Name, d.HeaderRow, d.Columns)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("строк %d: %+v", len(rows), rows)
	}
	for i, r := range rows {
		if r.FormNo == nil || *r.FormNo != i+1 || r.RowNo != 6+i || r.Locator != Locator("Вопросы", 6+i) {
			t.Errorf("строка %d: %+v", i, r)
		}
	}
	if rows[0].ExternalID != "TH-AAAA2222" || rows[0].Ref != "Монолит, ПД-1, лист 5" || rows[0].Answer != "" || rows[0].Locator != "Вопросы!R6" {
		t.Errorf("строка 1: %+v", rows[0])
	}
	if len(rows[0].Raw) < 6 {
		t.Errorf("Raw должен быть дополнен: %v", rows[0].Raw)
	}
}
