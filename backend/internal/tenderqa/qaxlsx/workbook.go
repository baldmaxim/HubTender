package qaxlsx

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Ошибки чтения книги — тексты показываются пользователю.
var (
	ErrFileTooLarge    = errors.New("файл больше допустимого размера")
	ErrNotXlsx         = errors.New("не удалось открыть файл как книгу Excel (.xlsx/.xlsm)")
	ErrTooManySheets   = errors.New("в книге слишком много листов")
	ErrTooManyRows     = errors.New("на листе слишком много строк")
	ErrCellTooLong     = errors.New("в книге есть ячейка длиннее допустимого")
	ErrSheetNotFound   = errors.New("лист не найден")
	ErrHeaderRowNumber = errors.New("номер строки шапки вне листа")
)

// Limits — ограничения на входной файл (docs/TENDER_QA.md §5). Нулевые поля заменяются значениями по умолчанию.
type Limits struct {
	MaxFileBytes      int64 // размер файла
	MaxSheets         int
	MaxRows           int   // строк на лист
	MaxCellRunes      int   // символов в ячейке
	UnzipSizeLimit    int64 // суммарный распакованный размер (защита от zip-бомб)
	UnzipXMLSizeLimit int64 // размер одного XML, выше — excelize распаковывает его на диск
}

// DefaultLimits — ≤15 МБ, ≤20 листов, ≤5000 строк, ячейка ≤32 000.
func DefaultLimits() Limits {
	return Limits{
		MaxFileBytes: 15 << 20, MaxSheets: 20, MaxRows: 5000, MaxCellRunes: MaxCellRunes,
		UnzipSizeLimit: 256 << 20, UnzipXMLSizeLimit: 32 << 20,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxFileBytes <= 0 {
		l.MaxFileBytes = d.MaxFileBytes
	}
	if l.MaxSheets <= 0 {
		l.MaxSheets = d.MaxSheets
	}
	if l.MaxRows <= 0 {
		l.MaxRows = d.MaxRows
	}
	if l.MaxCellRunes <= 0 {
		l.MaxCellRunes = d.MaxCellRunes
	}
	if l.UnzipSizeLimit <= 0 {
		l.UnzipSizeLimit = d.UnzipSizeLimit
	}
	if l.UnzipXMLSizeLimit <= 0 || l.UnzipXMLSizeLimit > l.UnzipSizeLimit {
		l.UnzipXMLSizeLimit = min(d.UnzipXMLSizeLimit, l.UnzipSizeLimit)
	}
	return l
}

// mergeRange — объединённый диапазон (1-based, включительно).
type mergeRange struct{ r1, c1, r2, c2 int }

type sheetData struct {
	rows   [][]string
	merges []mergeRange
}

// Workbook — открытая книга: значения всех листов прочитаны в память, файл excelize держится
// только для картинок и «сырых» значений. Закрывать через Close.
type Workbook struct {
	f      *excelize.File
	limits Limits
	names  []string
	sheets map[string]*sheetData
	pics   map[string]map[int][]RowImage
}

// OpenWorkbook открывает xlsx/xlsm из памяти с лимитами. Формулы не вычисляются, макросы не исполняются.
func OpenWorkbook(data []byte, limits Limits) (*Workbook, error) {
	limits = limits.withDefaults()
	if int64(len(data)) > limits.MaxFileBytes {
		return nil, fmt.Errorf("%w (%d МБ, максимум %d МБ)", ErrFileTooLarge, len(data)>>20, limits.MaxFileBytes>>20)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit: limits.UnzipSizeLimit, UnzipXMLSizeLimit: limits.UnzipXMLSizeLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotXlsx, err)
	}
	w := &Workbook{
		f: f, limits: limits, names: f.GetSheetList(),
		sheets: map[string]*sheetData{}, pics: map[string]map[int][]RowImage{},
	}
	if len(w.names) > limits.MaxSheets {
		_ = f.Close()
		return nil, fmt.Errorf("%w (%d, максимум %d)", ErrTooManySheets, len(w.names), limits.MaxSheets)
	}
	for _, name := range w.names {
		sd, err := w.loadSheet(name)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		w.sheets[name] = sd
	}
	return w, nil
}

// loadSheet читает значения листа потоком, проверяя лимиты строк и длины ячеек.
func (w *Workbook) loadSheet(name string) (*sheetData, error) {
	it, err := w.f.Rows(name)
	if err != nil {
		return nil, fmt.Errorf("лист «%s»: %w", name, err)
	}
	defer it.Close()
	sd := &sheetData{}
	rowNo := 0
	for it.Next() {
		rowNo++
		cols, err := it.Columns()
		if err != nil {
			return nil, fmt.Errorf("лист «%s», строка %d: %w", name, rowNo, err)
		}
		for i, c := range cols {
			if len(c) > w.limits.MaxCellRunes && len([]rune(c)) > w.limits.MaxCellRunes {
				return nil, fmt.Errorf("%w: лист «%s», строка %d (максимум %d символов)", ErrCellTooLong, name, rowNo, w.limits.MaxCellRunes)
			}
			cols[i] = strings.ReplaceAll(c, "\r\n", "\n")
		}
		if rowNo > w.limits.MaxRows && !rowIsEmpty(cols) {
			return nil, fmt.Errorf("%w: лист «%s» (максимум %d)", ErrTooManyRows, name, w.limits.MaxRows)
		}
		if rowNo <= w.limits.MaxRows {
			sd.rows = append(sd.rows, cols)
		}
	}
	if err := it.Error(); err != nil {
		return nil, fmt.Errorf("лист «%s»: %w", name, err)
	}
	// Хвостовые пустые строки не нужны.
	for len(sd.rows) > 0 && rowIsEmpty(sd.rows[len(sd.rows)-1]) {
		sd.rows = sd.rows[:len(sd.rows)-1]
	}
	merged, err := w.f.GetMergeCells(name, true)
	if err == nil {
		for _, m := range merged {
			c1, r1, e1 := excelize.CellNameToCoordinates(m.GetStartAxis())
			c2, r2, e2 := excelize.CellNameToCoordinates(m.GetEndAxis())
			if e1 == nil && e2 == nil {
				sd.merges = append(sd.merges, mergeRange{r1: r1, c1: c1, r2: r2, c2: c2})
			}
		}
	}
	return sd, nil
}

// Close освобождает файл (и временные файлы excelize).
func (w *Workbook) Close() error { return w.f.Close() }

// SheetNames — имена листов по порядку.
func (w *Workbook) SheetNames() []string { return append([]string(nil), w.names...) }

func (w *Workbook) sheet(name string) (*sheetData, error) {
	sd, ok := w.sheets[name]
	if !ok {
		return nil, fmt.Errorf("%w: «%s»", ErrSheetNotFound, name)
	}
	return sd, nil
}

// rawValue — значение ячейки без форматирования (для дат: серийное число). row, col — 1-based.
func (w *Workbook) rawValue(sheet string, row, col int) string {
	cell, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return ""
	}
	v, err := w.f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil {
		return ""
	}
	return v
}

var rePackageID = regexp.MustCompile(`TH-P-[A-Z0-9]{8}`)

// packageScanRows — сколько первых строк листа просматривается при поиске ID пакета.
const packageScanRows = 6

// DetectPackagePublicID ищет «TH-P-XXXXXXXX» в первых 6 строках любого листа.
func (w *Workbook) DetectPackagePublicID() string {
	for _, name := range w.names {
		rows := w.sheets[name].rows
		for i := 0; i < len(rows) && i < packageScanRows; i++ {
			for _, c := range rows[i] {
				if m := rePackageID.FindString(c); m != "" {
					return m
				}
			}
		}
	}
	return ""
}
