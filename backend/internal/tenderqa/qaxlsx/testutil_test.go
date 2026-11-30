package qaxlsx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// mustWrite сериализует книгу в байты.
func mustWrite(t *testing.T, f *excelize.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = f.Close()
	return buf.Bytes()
}

// setRow пишет значения строки (row — 1-based); пустая строка пропускается, число — SetCellInt.
func setRow(t *testing.T, f *excelize.File, sheet string, row int, vals ...any) {
	t.Helper()
	for i, v := range vals {
		cell, _ := excelize.CoordinatesToCellName(i+1, row)
		var err error
		switch x := v.(type) {
		case nil:
			continue
		case string:
			if x == "" {
				continue
			}
			err = f.SetCellStr(sheet, cell, x)
		case int:
			err = f.SetCellInt(sheet, cell, int64(x))
		default:
			t.Fatalf("setRow: тип %T", v)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// testPNG — маленькая PNG-картинка w×h.
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 5), G: uint8(y * 5), B: 100, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rewriteZip пересобирает zip, позволяя заменить/добавить файлы.
func rewriteZip(t *testing.T, data []byte, edit func(name string, body []byte) []byte, extra map[string][]byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		if edit != nil {
			body = edit(zf.Name, body)
		}
		w, _ := zw.Create(zf.Name)
		_, _ = w.Write(body)
	}
	for name, body := range extra {
		w, _ := zw.Create(name)
		_, _ = w.Write(body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// toXlsm превращает книгу в «макрос-книгу»: меняет content type и добавляет vbaProject.bin.
func toXlsm(t *testing.T, data []byte) []byte {
	t.Helper()
	return rewriteZip(t, data, func(name string, body []byte) []byte {
		if name == "[Content_Types].xml" {
			s := strings.Replace(string(body),
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml",
				"application/vnd.ms-excel.sheet.macroEnabled.main+xml", 1)
			return []byte(s)
		}
		return body
	}, map[string][]byte{"xl/vbaProject.bin": []byte("not really a macro")})
}
