// Package tenderkp — чистые правила «КП тендера» (docs/TENDER_KP.md): нормализация
// раздела и имени файла, номер тендера из имени папки, тип файла. Общие для
// HTTP-обработчика и CLI переноса (cmd/kp-import).
package tenderkp

import (
	"errors"
	"mime"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Предельные длины в символах (рунах).
const (
	MaxFolderLen   = 300
	MaxFileNameLen = 255
	maxMimeLen     = 127
)

// InvalidError — недопустимый раздел или имя файла (HTTP 400); текст готов для клиента.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(msg string) error { return &InvalidError{Msg: msg} }

// IsInvalid сообщает, что ошибка — отказ нормализации.
func IsInvalid(err error) bool {
	var ie *InvalidError
	return errors.As(err, &ie)
}

func hasBadRunes(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// NormalizeFolder приводит раздел к виду «a/b/c»: разделители «/» и «\», trim каждого
// сегмента, пустые сегменты выкидываются, «.» и «..» — ошибка, длина ≤ 300 символов.
// Пустая строка — корень.
func NormalizeFolder(raw string) (string, error) {
	if hasBadRunes(raw) {
		return "", invalid("раздел содержит недопустимые символы")
	}
	parts := strings.Split(strings.ReplaceAll(raw, `\`, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "":
			continue
		case ".", "..":
			return "", invalid("раздел не может содержать «.» и «..»")
		}
		out = append(out, p)
	}
	folder := strings.Join(out, "/")
	if utf8.RuneCountInString(folder) > MaxFolderLen {
		return "", invalid("раздел длиннее 300 символов")
	}
	return folder, nil
}

// NormalizeFileName оставляет базовое имя (после последнего «/» или «\»), trim;
// пустое, «.»/«..» и длиннее 255 символов — ошибка.
func NormalizeFileName(raw string) (string, error) {
	if hasBadRunes(raw) {
		return "", invalid("имя файла содержит недопустимые символы")
	}
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(raw, `\`, "/")))
	if name == "" || name == "." || name == ".." || name == "/" {
		return "", invalid("имя файла не задано")
	}
	if utf8.RuneCountInString(name) > MaxFileNameLen {
		return "", invalid("имя файла длиннее 255 символов")
	}
	return name, nil
}

var tenderNumberRe = regexp.MustCompile(`^(\d+(?:-\d+)?)\.`)

// TenderNumber достаёт номер тендера из имени папки («321. ЗУ 14-17» → «321»,
// «309-310. …» → «309-310»); ok=false — номера нет.
func TenderNumber(folderName string) (string, bool) {
	m := tenderNumberRe.FindStringSubmatch(strings.TrimSpace(folderName))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// FolderFromArchivePath выделяет раздел и имя файла из пути в архиве переноса
// «<статус>/<тендер>/<папка КП>/<раздел>/<файл>». Нет сегмента «<папка КП>/» —
// берётся путь после «<статус>/<тендер>/». Раздел нормализуется.
func FolderFromArchivePath(archivePath, status, tender, kpFolder string) (folder, fileName string, err error) {
	p := strings.ReplaceAll(archivePath, `\`, "/")
	base := status + "/" + tender + "/"
	rest := strings.TrimPrefix(p, base)
	if kpFolder != "" && strings.HasPrefix(rest, kpFolder+"/") {
		rest = strings.TrimPrefix(rest, kpFolder+"/")
	}
	dir, file := path.Split(rest)
	if folder, err = NormalizeFolder(dir); err != nil {
		return "", "", err
	}
	if fileName, err = NormalizeFileName(file); err != nil {
		return "", "", err
	}
	return folder, fileName, nil
}

const defaultMime = "application/octet-stream"

var mimeByExt = map[string]string{
	".pdf": "application/pdf", ".doc": "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".csv":  "text/csv", ".txt": "text/plain", ".zip": "application/zip",
	".rar": "application/vnd.rar", ".7z": "application/x-7z-compressed",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".tif": "image/tiff", ".tiff": "image/tiff",
	".dwg": "application/acad", ".dxf": "image/vnd.dxf",
	".msg": "application/vnd.ms-outlook", ".eml": "message/rfc822",
}

// ResolveMime: тип из заголовка части (без параметров), иначе по расширению имени,
// иначе application/octet-stream. Содержимое не нюхается; заголовок клиента проверяется
// на синтаксис.
func ResolveMime(partContentType, fileName string) string {
	if ct := strings.TrimSpace(partContentType); ct != "" {
		if mt, _, err := mime.ParseMediaType(ct); err == nil && len(mt) <= maxMimeLen && mt != defaultMime && !hasBadRunes(mt) {
			return mt
		}
	}
	ext := strings.ToLower(path.Ext(fileName))
	if m, ok := mimeByExt[ext]; ok {
		return m
	}
	if ext != "" {
		if m := mime.TypeByExtension(ext); m != "" {
			if mt, _, err := mime.ParseMediaType(m); err == nil {
				return mt
			}
		}
	}
	return defaultMime
}

// InlineMimes — типы, которые разрешено показывать в браузере (inline).
var InlineMimes = map[string]bool{
	"application/pdf": true,
	"image/png":       true, "image/jpeg": true, "image/gif": true, "image/webp": true,
}
