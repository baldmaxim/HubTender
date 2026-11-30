package qaxlsx

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// maxPicturesPerSheet — защита от листов с тысячами вставленных картинок.
const maxPicturesPerSheet = 200

// picturesByRow возвращает картинки листа по номеру строки якорной ячейки (1-based).
// Ошибки чтения картинок не критичны: возвращается то, что удалось прочитать.
func (w *Workbook) picturesByRow(sheet string) map[int][]RowImage {
	if cached, ok := w.pics[sheet]; ok {
		return cached
	}
	res := map[int][]RowImage{}
	w.pics[sheet] = res

	cells, err := w.f.GetPictureCells(sheet)
	if err != nil {
		return res
	}
	total := 0
	for _, cell := range cells {
		col, row, err := excelize.CellNameToCoordinates(cell)
		if err != nil {
			continue
		}
		pics, err := w.f.GetPictures(sheet, cell)
		if err != nil {
			continue
		}
		for i, p := range pics {
			if total >= maxPicturesPerSheet || int64(len(p.File)) > w.limits.MaxFileBytes {
				return res
			}
			ext := strings.ToLower(strings.TrimPrefix(p.Extension, "."))
			if ext == "" {
				ext = "bin"
			}
			name := fmt.Sprintf("%s_%s", sanitizeFileName(sheet), cell)
			if len(pics) > 1 {
				name = fmt.Sprintf("%s_%d", name, i+1)
			}
			res[row] = append(res[row], RowImage{Cell: cell, Col: col - 1, Name: name + "." + ext, Ext: ext, Data: p.File})
			total++
		}
	}
	return res
}

// sanitizeFileName оставляет в имени буквы, цифры, «-», «_».
func sanitizeFileName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '-' || r == '_', r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= 'а' && r <= 'я', r >= 'А' && r <= 'Я':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// MimeByExt — MIME картинки по расширению без точки.
func MimeByExt(ext string) string {
	switch strings.ToLower(ext) {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "bmp":
		return "image/bmp"
	case "tif", "tiff":
		return "image/tiff"
	default:
		return "application/octet-stream"
	}
}
