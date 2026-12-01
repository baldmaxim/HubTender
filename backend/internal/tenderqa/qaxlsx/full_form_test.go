package qaxlsx

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func fullDate(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestBuildFullFormLayout(t *testing.T) {
	data, err := BuildFullForm(FullFormInput{
		Title: "ЖК «Знаки»", ObjectAddress: "г. Москва, ул. Тестовая, 1",
		Rows: []FullFormRow{
			{FormNo: 1, Ref: "КР, ШИФР-7", Text: "Вопрос 1", Note: "Пояснение", Answer: "Ответ 1", Decision: "Решение 1", SentOn: fullDate(2026, 11, 20)},
			{FormNo: 2, Text: "Вопрос 2", SentOn: fullDate(2026, 11, 5)},
			{FormNo: 3, Text: "Вопрос 3"},
			{FormNo: 4, Text: "=1+1", SentOn: fullDate(2026, 11, 20)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	get := func(c string) string { v, _ := f.GetCellValue("Вопросы", c); return v }

	if get("A1") != "Вопросы по тендеру на выполнение комплекса проектных, строительных, строительно-монтажных работ по строительству Объекта:" ||
		get("A2") != "«ЖК «Знаки»»" || get("A3") != "Расположенного по адресу: г. Москва, ул. Тестовая, 1" || get("A4") != "" {
		t.Errorf("заголовок: %q %q %q %q", get("A1"), get("A2"), get("A3"), get("A4"))
	}
	merged, _ := f.GetMergeCells("Вопросы")
	if len(merged) != 3 || merged[0].GetStartAxis() != "A1" || merged[0].GetEndAxis() != "E1" {
		t.Errorf("объединения: %v", merged)
	}
	for i, h := range []string{"№", "Раздел, шифр, лист", "Вопросы участника тендера", "Ответ Заказчика", "Принятое решение"} {
		hc, _ := excelize.CoordinatesToCellName(i+1, 5)
		nc, _ := excelize.CoordinatesToCellName(i+1, 6)
		if get(hc) != h || get(nc) != string(rune('1'+i)) {
			t.Errorf("шапка %s=%q нумерация %s=%q", hc, get(hc), nc, get(nc))
		}
	}
	if get("F5") != "" {
		t.Error("лишняя колонка F")
	}

	// Группы: 05.11, 20.11, «Не направлено» — последней; номер группы в A, подпись в C.
	for cell, w := range map[string]string{
		"A7": "1", "C7": "Направлено 05.11.2026", "A8": "2", "C8": "Вопрос 2",
		"A9": "2", "C9": "Направлено 20.11.2026", "A10": "1", "B10": "КР, ШИФР-7", "C10": "Вопрос 1\nПояснение: Пояснение",
		"D10": "Ответ 1", "E10": "Решение 1", "A11": "4", "C11": "=1+1",
		"A12": "3", "C12": "Не направлено", "A13": "3", "C13": "Вопрос 3", "A14": "",
	} {
		if get(cell) != w {
			t.Errorf("%s = %q, want %q", cell, get(cell), w)
		}
	}
	if ct, _ := f.GetCellType("Вопросы", "C11"); ct == excelize.CellTypeFormula {
		t.Error("C11 не должна быть формулой")
	}

	styleOf := func(c string) *excelize.Style {
		id, _ := f.GetCellStyle("Вопросы", c)
		st, err := f.GetStyle(id)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := styleOf("A5"); len(st.Fill.Color) == 0 || st.Fill.Color[0] != "595959" || st.Font == nil || !st.Font.Bold || st.Font.Color != "FFFFFF" {
		t.Errorf("шапка: %+v %+v", st.Fill, st.Font)
	}
	if st := styleOf("A6"); len(st.Fill.Color) == 0 || st.Fill.Color[0] != "808080" {
		t.Errorf("нумерация: %+v", st.Fill)
	}
	for _, c := range []string{"A7", "B7", "E7"} {
		if st := styleOf(c); len(st.Fill.Color) == 0 || st.Fill.Color[0] != "B4C6E7" {
			t.Errorf("группа %s: %+v", c, st.Fill)
		}
	}
	if st := styleOf("C7"); st.Font == nil || !st.Font.Bold {
		t.Errorf("подпись группы не жирная: %+v", st.Font)
	}
	if st := styleOf("E10"); len(st.Border) == 0 || st.Alignment == nil || !st.Alignment.WrapText || st.Alignment.Horizontal != "center" {
		t.Errorf("E10: %+v", st)
	}
	for col, w := range map[string]float64{"A": 6, "B": 22, "C": 70, "D": 55, "E": 45} {
		if got, _ := f.GetColWidth("Вопросы", col); got < w-0.5 || got > w+0.5 {
			t.Errorf("ширина %s = %v, want %v", col, got, w)
		}
	}
	if panes, err := f.GetPanes("Вопросы"); err != nil || !panes.Freeze || panes.YSplit != 6 {
		t.Errorf("панели: %+v, %v", panes, err)
	}
}

func TestBuildFullFormPictureAndHeight(t *testing.T) {
	data, err := BuildFullForm(FullFormInput{Rows: []FullFormRow{{
		FormNo: 1, Text: "Схема", Decision: "Решение " + strings.Repeat("я", 400),
		Images: []FormImage{{Name: "схема.png", Data: testPNG(t, 200, 100), Ext: "png"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	defer f.Close()
	if pics, err := f.GetPictures("Вопросы", "C8"); err != nil || len(pics) != 1 {
		t.Fatalf("картинка в C8: %d, %v", len(pics), err)
	}
	// Высота учитывает длинное решение (≈ 400 символов / 48 в строке ≈ 9 строк).
	if h, _ := f.GetRowHeight("Вопросы", 8); h < 9*15 {
		t.Errorf("высота строки %v не учитывает решение", h)
	}
}

// Большие скриншоты (шире 2400 px или высокие) встраиваются картинкой, а не уходят в «Вложение: …».
func TestBuildFullFormLargePictures(t *testing.T) {
	data, err := BuildFullForm(FullFormInput{Rows: []FullFormRow{
		{FormNo: 1, Text: "Широкий", Images: []FormImage{{Name: "w.png", Data: testPNG(t, 2560, 1440), Ext: "png"}}},
		{FormNo: 2, Text: "Высокий", Images: []FormImage{{Name: "h.png", Data: testPNG(t, 1200, 3000), Ext: "png"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	defer f.Close()
	for _, c := range []string{"C8", "C9"} {
		if pics, err := f.GetPictures("Вопросы", c); err != nil || len(pics) != 1 {
			t.Errorf("картинка в %s: %d, %v", c, len(pics), err)
		}
		if v, _ := f.GetCellValue("Вопросы", c); strings.Contains(v, "Вложение") {
			t.Errorf("%s: картинка ушла в список: %q", c, v)
		}
	}
}
