package qaxlsx

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // декодеры для размеров картинок
	_ "image/png"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// FormSheetName — имя листа формы для заказчика.
const FormSheetName = "Вопросы"

// Строка шапки таблицы и первая строка данных (docs/TENDER_QA.md §4).
const (
	formHeaderRow = 5
	formFirstRow  = 6
)

// Колонки формы: №, раздел/шифр/лист, вопрос, основание, ответ, ID строки.
var formHeaders = []string{"№", "Раздел, шифр, лист", "Вопрос", "Основание", "Ответ заказчика", "ID строки (не изменять)"}

var formWidths = []float64{6, 28, 70, 30, 60, 18}

// Геометрия для строк с картинками.
const (
	charsPerLine       = 75    // оценка символов в строке колонки «Вопрос» (ширина 70)
	answerCharsPerLine = 64    // то же для колонки «Ответ заказчика» (ширина 60)
	pointsPerLine      = 15.0  // высота строки текста, pt
	maxRowPoints       = 400.0 // предел высоты строки Excel — 409,5 pt
	pxPerPoint         = 4.0 / 3.0
	maxImageWidthPx    = 480.0
	minImageWidthPx    = 150.0 // уже этого картинка нечитаема — уходит в список «Вложение»
	imageGapPx         = 6.0
)

// FormImage — картинка вопроса для колонки «Вопрос».
type FormImage struct {
	Name string
	Data []byte
	Ext  string // «png», «.jpg», «jpeg»
}

// FormRow — строка формы.
type FormRow struct {
	FormNo     int
	ExternalID string
	Ref        string // уже собранное «раздел, шифр, лист»
	Text       string
	Basis      string
	Note       string // пояснение для заказчика, выгружается только при IncludeNotes
	Answer     string // текущий ответ заказчика; пусто — ячейка остаётся для заполнения
	Images     []FormImage
}

// FormInput — данные формы для заказчика.
type FormInput struct {
	Title           string // название объекта
	ObjectAddress   string
	ClientName      string
	TenderNumber    string
	PackageNumber   int // 0 — полная форма без пакета: в шапке нет номера и ID пакета
	PackageDate     time.Time
	PackagePublicID string
	IncludeNotes    bool
	Rows            []FormRow
}

// BuildCustomerForm строит xlsx «Вопросы участника тендера» (template base-v1).
// Пишутся только строки и целые числа — формул нет; текст, начинающийся с «=», «+», «-», «@»,
// остаётся строкой.
func BuildCustomerForm(in FormInput) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	if err := f.SetSheetName("Sheet1", FormSheetName); err != nil {
		return nil, err
	}
	sh := FormSheetName

	st, err := newFormStyles(f)
	if err != nil {
		return nil, err
	}

	if err := writeFormTitle(f, sh, in, st); err != nil {
		return nil, err
	}
	for i, h := range formHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, formHeaderRow)
		if err := f.SetCellStr(sh, cell, h); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sh, cell, cell, st.header); err != nil {
			return nil, err
		}
	}
	for i, w := range formWidths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetColWidth(sh, col, col, w); err != nil {
			return nil, err
		}
	}

	for i, row := range in.Rows {
		if err := writeFormRow(f, sh, formFirstRow+i, row, in.IncludeNotes, st); err != nil {
			return nil, err
		}
	}

	if err := f.SetPanes(sh, &excelize.Panes{
		Freeze: true, YSplit: formHeaderRow, TopLeftCell: fmt.Sprintf("A%d", formFirstRow), ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: fmt.Sprintf("A%d", formFirstRow), ActiveCell: fmt.Sprintf("A%d", formFirstRow), Pane: "bottomLeft"}},
	}); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type formStyles struct{ title, header, body, answer, id int }

func newFormStyles(f *excelize.File) (formStyles, error) {
	border := []excelize.Border{
		{Type: "left", Color: "808080", Style: 1}, {Type: "right", Color: "808080", Style: 1},
		{Type: "top", Color: "808080", Style: 1}, {Type: "bottom", Color: "808080", Style: 1},
	}
	var st formStyles
	var err error
	if st.title, err = f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"},
	}); err != nil {
		return st, err
	}
	if st.header, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9D9D9"}},
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "center", Horizontal: "center"},
	}); err != nil {
		return st, err
	}
	if st.body, err = f.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"},
	}); err != nil {
		return st, err
	}
	if st.answer, err = f.NewStyle(&excelize.Style{
		Border:    border,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF2CC"}},
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"},
	}); err != nil {
		return st, err
	}
	st.id = st.body
	return st, nil
}

// writeFormTitle пишет A1–A3 (A3 содержит ID пакета — по нему ответный файл узнаётся).
func writeFormTitle(f *excelize.File, sh string, in FormInput, st formStyles) error {
	object := "Объект: " + CleanText(in.Title)
	if addr := strings.TrimSpace(CleanText(in.ObjectAddress)); addr != "" {
		object += ", адрес: " + addr
	}
	var line3 []string
	if c := strings.TrimSpace(CleanText(in.ClientName)); c != "" {
		line3 = append(line3, "Заказчик: "+c+".")
	}
	if n := strings.TrimSpace(CleanText(in.TenderNumber)); n != "" {
		line3 = append(line3, "Тендер № "+n+".")
	}
	if in.PackageNumber == 0 {
		line3 = append(line3, "Все вопросы и ответы на "+in.PackageDate.Format("02.01.2006")+".")
	} else {
		line3 = append(line3, fmt.Sprintf("Пакет вопросов № %d от %s.", in.PackageNumber, in.PackageDate.Format("02.01.2006")))
		line3 = append(line3, "ID пакета: "+CleanText(in.PackagePublicID))
	}

	lines := []string{"Вопросы участника тендера (ООО «СУ-10»)", object, strings.Join(line3, " ")}
	for i, text := range lines {
		cell := fmt.Sprintf("A%d", i+1)
		if err := f.SetCellStr(sh, cell, truncateRunes(text, MaxCellRunes)); err != nil {
			return err
		}
		if err := f.MergeCell(sh, cell, fmt.Sprintf("F%d", i+1)); err != nil {
			return err
		}
		if err := f.SetCellStyle(sh, cell, cell, st.title); err != nil {
			return err
		}
	}
	return f.SetRowHeight(sh, 1, 20)
}

// writeFormRow пишет одну строку формы; картинки вопроса кладутся под текстом в колонке «Вопрос».
func writeFormRow(f *excelize.File, sh string, r int, row FormRow, withNotes bool, st formStyles) error {
	text := CleanText(row.Text)
	if withNotes {
		if note := strings.TrimSpace(CleanText(row.Note)); note != "" {
			text += "\nПояснение: " + note
		}
	}

	pics, extra := planPictures(row.Images, estimateTextPoints(text))
	if len(extra) > 0 {
		text += "\nВложение: " + strings.Join(extra, "\nВложение: ")
	}
	text = truncateRunes(text, MaxCellRunes)

	cell := func(col int) string { c, _ := excelize.CoordinatesToCellName(col, r); return c }
	if err := f.SetCellInt(sh, cell(1), int64(row.FormNo)); err != nil {
		return err
	}
	strs := map[int]string{
		2: CleanText(row.Ref), 3: text, 4: CleanText(row.Basis), 6: CleanText(row.ExternalID),
	}
	if answer := CleanText(row.Answer); answer != "" {
		strs[5] = truncateRunes(answer, MaxCellRunes)
	}
	for col, v := range strs {
		if err := f.SetCellStr(sh, cell(col), v); err != nil {
			return err
		}
	}
	styles := []int{st.body, st.body, st.body, st.body, st.answer, st.id}
	for i, s := range styles {
		if err := f.SetCellStyle(sh, cell(i+1), cell(i+1), s); err != nil {
			return err
		}
	}

	return placePictures(f, sh, r, cell(3), text, pics, estimateTextPoints(CleanText(row.Answer))*charsPerLine/answerCharsPerLine)
}

// placePictures задаёт высоту строки (текст + картинки, не меньше otherPoints — высоты соседних колонок)
// и кладёт картинки в ячейку picCell под текстом.
func placePictures(f *excelize.File, sh string, r int, picCell, text string, pics []plannedPicture, otherPoints float64) error {
	if len(pics) == 0 {
		return nil
	}
	total := estimateTextPoints(text)
	for _, p := range pics {
		total += (p.heightPx + imageGapPx) / pxPerPoint
	}
	total = max(total, otherPoints)
	if err := f.SetRowHeight(sh, r, min(total+4, 409)); err != nil {
		return err
	}
	offset := estimateTextPoints(text) * pxPerPoint
	for _, p := range pics {
		err := f.AddPictureFromBytes(sh, picCell, &excelize.Picture{
			Extension: p.ext,
			File:      p.data,
			Format: &excelize.GraphicOptions{
				OffsetY: int(offset), OffsetX: 2, ScaleX: p.scale, ScaleY: p.scale,
				LockAspectRatio: true, Positioning: "oneCell", Name: p.name,
			},
		})
		if err != nil {
			return err
		}
		offset += p.heightPx + imageGapPx
	}
	return nil
}

type plannedPicture struct {
	name, ext string
	data      []byte
	scale     float64
	heightPx  float64
}

// planPictures отбирает картинки, помещающиеся в строку (≤ ~400 pt), остальные уходят в список «Вложение».
func planPictures(images []FormImage, textPoints float64) ([]plannedPicture, []string) {
	var pics []plannedPicture
	var extra []string
	used := textPoints
	for _, img := range images {
		ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(img.Ext), "."))
		if ext == "jpg" {
			ext = "jpeg"
		}
		name := CleanText(img.Name)
		if (ext != "png" && ext != "jpeg") || len(img.Data) == 0 {
			extra = append(extra, name)
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(img.Data))
		if err != nil || cfg.Width == 0 || cfg.Height == 0 {
			extra = append(extra, name)
			continue
		}
		scale := 1.0
		if w := float64(cfg.Width); w > maxImageWidthPx {
			scale = maxImageWidthPx / w
		}
		room := (maxRowPoints - used) * pxPerPoint
		if h := float64(cfg.Height) * scale; h > room {
			scale = scale * room / h
		}
		// Мелкая по природе картинка (иконка) остаётся картинкой; отбрасываем только ужатую до нечитаемой.
		if scale*float64(cfg.Width) < min(minImageWidthPx, float64(cfg.Width))*0.999 {
			extra = append(extra, name)
			continue
		}
		h := float64(cfg.Height) * scale
		used += (h + imageGapPx) / pxPerPoint
		pics = append(pics, plannedPicture{
			name: name, ext: "." + ext, data: img.Data, scale: scale, heightPx: h,
		})
	}
	return pics, extra
}

// estimateTextPoints — оценка высоты текста в колонке «Вопрос» в пунктах.
func estimateTextPoints(text string) float64 {
	lines := 0
	for _, l := range strings.Split(text, "\n") {
		n := len([]rune(l))
		lines += max(1, (n+charsPerLine-1)/charsPerLine)
	}
	return float64(lines) * pointsPerLine
}
