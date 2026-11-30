package qaxlsx

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// answerForm — ответная форма: шапка в строке 5, строки перемешаны, часть ответов пуста.
func answerForm(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 3, "Заказчик: ООО. Пакет вопросов № 1 от 19.11.2026. ID пакета: TH-P-ZZZZ9999")
	setRow(t, f, sh, 5, "№", "Раздел, шифр, лист", "Вопрос", "Основание", "Ответ заказчика", "ID строки (не изменять)")
	setRow(t, f, sh, 6, 3, "Фасады", "Третий вопрос", "", "Ответ на третий", "th-cccc4444")
	setRow(t, f, sh, 7, 1, "Монолит", "Первый вопрос", "ТЗ", "", "TH-AAAA2222")
	setRow(t, f, sh, 8, 2, "", "Второй вопрос", "", "Ответ на второй", "TH-BBBB3333")
	setRow(t, f, sh, 10, "", "", "", "", "", "") // пустая строка внутри данных
	setRow(t, f, sh, 11, 4, "", "Четвёртый (ID удалён)", "", "Ответ без ID", "")
	return mustWrite(t, f)
}

func TestReadAnswerRowsShuffledAndBlank(t *testing.T) {
	w, err := OpenWorkbook(answerForm(t), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.DetectPackagePublicID(); got != "TH-P-ZZZZ9999" {
		t.Errorf("ID пакета = %q", got)
	}
	d := w.SheetsPreview()[0].Detected
	if d.HeaderRow != 5 {
		t.Fatalf("HeaderRow = %d", d.HeaderRow)
	}
	rows, err := w.ReadAnswerRows("Вопросы", d.HeaderRow, d.Columns)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("строк %d, ожидалось 4 (пустая пропущена): %+v", len(rows), rows)
	}
	type exp struct {
		no     int
		id     string
		answer string
		loc    string
	}
	want := []exp{
		{3, "TH-CCCC4444", "Ответ на третий", "Вопросы!R6"},
		{1, "TH-AAAA2222", "", "Вопросы!R7"},
		{2, "TH-BBBB3333", "Ответ на второй", "Вопросы!R8"},
		{4, "", "Ответ без ID", "Вопросы!R11"},
	}
	for i, e := range want {
		r := rows[i]
		if r.FormNo == nil || *r.FormNo != e.no || r.ExternalID != e.id || r.Answer != e.answer || r.Locator != e.loc {
			t.Errorf("строка %d: %+v", i, r)
		}
	}
	if rows[1].Ref != "Монолит" || rows[1].QuestionText != "Первый вопрос" {
		t.Errorf("поля строки 7: %+v", rows[1])
	}
}

func TestHeaderDetectionDoesNotConfuseAnswerColumns(t *testing.T) {
	f := excelize.NewFile()
	sh := "Лист1"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 1, "Шапка документа")
	setRow(t, f, sh, 4, "№", "Ответственный", "Дата", "Дата получения ответа", "Раздел, шифр, лист", "Вопросы участника тендера", "Ответ Заказчика", "Принятые решения СУ-10")
	setRow(t, f, sh, 5, "1", "2", "3", "4", "5", "6", "7", "8")
	setRow(t, f, sh, 6, 1, "Иванов И.И.", "", "", "ЭОМ", "Вопрос?", "Ответ!", "Принято")
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	d := w.SheetsPreview()[0].Detected
	want := map[string]int{ColFormNo: 0, ColExternalID: -1, ColRef: 4, ColQuestion: 5, ColAnswer: 6}
	if d.HeaderRow != 4 {
		t.Fatalf("HeaderRow = %d", d.HeaderRow)
	}
	for k, v := range want {
		if d.Columns[k] != v {
			t.Errorf("%s = %d, want %d (все: %v)", k, d.Columns[k], v, d.Columns)
		}
	}
	rows, _ := w.ReadAnswerRows(sh, d.HeaderRow, d.Columns)
	if len(rows) != 1 || rows[0].Answer != "Ответ!" || rows[0].QuestionText != "Вопрос?" {
		t.Errorf("строка нумерации должна быть пропущена: %+v", rows)
	}
}

func TestHeaderNotFound(t *testing.T) {
	f := excelize.NewFile()
	setRow(t, f, "Sheet1", 1, "Просто", "таблица")
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	d := w.SheetsPreview()[0].Detected
	if d.HeaderRow != 0 || d.Columns[ColQuestion] != -1 || d.Columns[ColAnswer] != -1 || len(d.Columns) != 5 {
		t.Errorf("detected: %+v", d)
	}
}

func TestMergedTwoRowHeader(t *testing.T) {
	f := excelize.NewFile()
	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 4, "№", "Вопрос", "Ответ")
	for _, c := range []string{"A", "B", "C"} {
		if err := f.MergeCell(sh, c+"4", c+"5"); err != nil {
			t.Fatal(err)
		}
	}
	setRow(t, f, sh, 6, 1, "Первый", "Да")
	setRow(t, f, sh, 7, 2, "Второй", "Нет")
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	d := w.SheetsPreview()[0].Detected
	rows, err := w.ReadAnswerRows(sh, d.HeaderRow, d.Columns)
	if err != nil || len(rows) != 2 || rows[0].RowNo != 6 || *rows[1].FormNo != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestReadAnswerRowsErrors(t *testing.T) {
	w, err := OpenWorkbook(answerForm(t), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.ReadAnswerRows("Нет такого", 5, nil); !errors.Is(err, ErrSheetNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := w.ReadAnswerRows("Вопросы", 999, map[string]int{}); !errors.Is(err, ErrHeaderRowNumber) {
		t.Errorf("err = %v", err)
	}
}

// Картинка в ячейке ответа (oneCell) привязывается к строке.
func TestAnswerRowPictures(t *testing.T) {
	f := excelize.NewFile()
	sh := "Вопросы"
	_ = f.SetSheetName("Sheet1", sh)
	setRow(t, f, sh, 1, "№", "Вопрос", "Ответ заказчика", "ID")
	setRow(t, f, sh, 2, 1, "Первый", "", "TH-AAAA2222")
	setRow(t, f, sh, 3, 2, "Второй", "см. схему", "TH-BBBB3333")
	err := f.AddPictureFromBytes(sh, "C3", &excelize.Picture{
		Extension: ".png", File: testPNG(t, 40, 30),
		Format: &excelize.GraphicOptions{Positioning: "oneCell"},
	})
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	d := w.SheetsPreview()[0].Detected
	rows, err := w.ReadAnswerRows(sh, d.HeaderRow, d.Columns)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if len(rows[0].Images) != 0 || len(rows[1].Images) != 1 {
		t.Fatalf("картинки: %+v / %+v", rows[0].Images, rows[1].Images)
	}
	img := rows[1].Images[0]
	if img.Cell != "C3" || img.Col != 2 || img.Ext != "png" || len(img.Data) == 0 || !strings.HasSuffix(img.Name, ".png") {
		t.Errorf("картинка: %+v", img)
	}
	if MimeByExt(img.Ext) != "image/png" {
		t.Error("MimeByExt")
	}
}

func TestPackageIDOnlyInFirstRows(t *testing.T) {
	f := excelize.NewFile()
	_, _ = f.NewSheet("Второй")
	setRow(t, f, "Sheet1", 7, "TH-P-LATE0001") // седьмая строка — уже не шапка
	setRow(t, f, "Второй", 2, "ID: TH-P-ABCD2345 (не изменять)")
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.DetectPackagePublicID(); got != "TH-P-ABCD2345" {
		t.Errorf("got %q", got)
	}

	f2 := excelize.NewFile()
	setRow(t, f2, "Sheet1", 7, "TH-P-LATE0001")
	w2, _ := OpenWorkbook(mustWrite(t, f2), Limits{})
	defer w2.Close()
	if got := w2.DetectPackagePublicID(); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestSheetsPreviewTrimsToTwelveRows(t *testing.T) {
	f := excelize.NewFile()
	for r := 1; r <= 30; r++ {
		setRow(t, f, "Sheet1", r, fmt.Sprintf("a%d", r), "", "c")
	}
	w, _ := OpenWorkbook(mustWrite(t, f), Limits{})
	defer w.Close()
	p := w.SheetsPreview()[0]
	if len(p.Rows) != 12 || len(p.Rows[0]) != 3 || p.Rows[11][0] != "a12" {
		t.Errorf("preview: %d строк, %v", len(p.Rows), p.Rows[0])
	}
}

func TestFormulasNotEvaluatedAndXlsmAccepted(t *testing.T) {
	f := excelize.NewFile()
	setRow(t, f, "Sheet1", 1, "№", "Вопрос", "Ответ")
	setRow(t, f, "Sheet1", 2, 1, "Q", "")
	if err := f.SetCellFormula("Sheet1", "C2", "SUM(1,2)"); err != nil {
		t.Fatal(err)
	}
	data := mustWrite(t, f)

	for name, d := range map[string][]byte{"xlsx": data, "xlsm": toXlsm(t, data)} {
		w, err := OpenWorkbook(d, Limits{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		det := w.SheetsPreview()[0].Detected
		rows, _ := w.ReadAnswerRows("Sheet1", det.HeaderRow, det.Columns)
		if len(rows) != 1 || rows[0].Answer == "3" {
			t.Errorf("%s: формула вычислена: %+v", name, rows)
		}
		_ = w.Close()
	}
}

func TestOpenWorkbookLimits(t *testing.T) {
	small := answerForm(t)

	if _, err := OpenWorkbook(small, Limits{MaxFileBytes: 100}); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("размер: %v", err)
	}
	if _, err := OpenWorkbook([]byte("это не zip"), Limits{}); !errors.Is(err, ErrNotXlsx) {
		t.Errorf("мусор: %v", err)
	}

	many := excelize.NewFile()
	for i := 2; i <= 21; i++ {
		_, _ = many.NewSheet(fmt.Sprintf("Л%d", i))
	}
	if _, err := OpenWorkbook(mustWrite(t, many), Limits{}); !errors.Is(err, ErrTooManySheets) {
		t.Errorf("листы: %v", err)
	}
	ok := excelize.NewFile()
	for i := 2; i <= 20; i++ {
		_, _ = ok.NewSheet(fmt.Sprintf("Л%d", i))
	}
	if w, err := OpenWorkbook(mustWrite(t, ok), Limits{}); err != nil {
		t.Errorf("20 листов допустимо: %v", err)
	} else {
		_ = w.Close()
	}

	rows := excelize.NewFile()
	for r := 1; r <= 12; r++ {
		setRow(t, rows, "Sheet1", r, "x")
	}
	if _, err := OpenWorkbook(mustWrite(t, rows), Limits{MaxRows: 10}); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("строки: %v", err)
	}

	cell := excelize.NewFile()
	setRow(t, cell, "Sheet1", 1, strings.Repeat("я", 51))
	if _, err := OpenWorkbook(mustWrite(t, cell), Limits{MaxCellRunes: 50}); !errors.Is(err, ErrCellTooLong) {
		t.Errorf("ячейка: %v", err)
	}
	// Предел по символам, не по байтам: 50 кириллических букв (100 байт) проходят.
	cell50 := excelize.NewFile()
	setRow(t, cell50, "Sheet1", 1, strings.Repeat("я", 50))
	if w, err := OpenWorkbook(mustWrite(t, cell50), Limits{MaxCellRunes: 50}); err != nil {
		t.Errorf("50 символов допустимо: %v", err)
	} else {
		_ = w.Close()
	}
}

func TestUnzipBombLimit(t *testing.T) {
	f := excelize.NewFile()
	big := strings.Repeat("повторяющийся текст ", 1500)
	for r := 1; r <= 30; r++ {
		_ = f.SetCellStr("Sheet1", fmt.Sprintf("A%d", r), big)
	}
	data := mustWrite(t, f)
	if _, err := OpenWorkbook(data, Limits{UnzipSizeLimit: 20_000}); err == nil {
		t.Error("ожидалась ошибка превышения распакованного размера")
	}
}

func TestHeaderDetectionIgnoresPunctuationCells(t *testing.T) {
	f := excelize.NewFile()
	setRow(t, f, "Sheet1", 1, "—", "№", "???", "Вопрос", "Ответ")
	w, err := OpenWorkbook(mustWrite(t, f), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if d := w.SheetsPreview()[0].Detected; d.HeaderRow != 1 || d.Columns[ColQuestion] != 3 || d.Columns[ColAnswer] != 4 {
		t.Errorf("detected: %+v", d)
	}
}
