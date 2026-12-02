// Package storage — файловое хранилище портала (S3-совместимое, Yandex Object Storage).
//
// Хранилище необязательно: без S3_BUCKET и ключей New возвращает nil, и репозитории
// работают по-старому (байты в bytea). Выдача файлов идёт через бэкенд, presigned URL
// не используются.
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"
)

// Области (area) ключей объектов.
const (
	AreaQAAttachments     = "qa-attachments"
	AreaQAPackages        = "qa-packages"
	AreaQASources         = "qa-sources"
	AreaObjectDocuments   = "object-documents"
	AreaObjectPhotos      = "object-photos"
	AreaObjectPhotoThumbs = "object-photo-thumbs"
	AreaKPFiles           = "kp-files"
)

const (
	defaultPrefix          = "hubtender/"
	maxExtLen              = 10
	unsafeScopeReplacement = "_"
	emptyScopeReplacement  = "_"
)

var (
	// ErrNotFound — объекта с таким ключом нет в хранилище.
	ErrNotFound = errors.New("storage: object not found")
	// ErrUnavailable — хранилище не отработало (сеть, права, бакет); отдаётся клиенту как 502.
	ErrUnavailable = errors.New("storage: unavailable")
)

// FileStore — минимальный интерфейс объектного хранилища.
type FileStore interface {
	// Put кладёт объект; size — длина r в байтах.
	Put(ctx context.Context, key, contentType string, r io.Reader, size int64) error
	// Get открывает объект; вызывающий закрывает тело. Нет объекта — ErrNotFound.
	Get(ctx context.Context, key string) (body io.ReadCloser, size int64, contentType string, err error)
	// Delete удаляет объект; отсутствующий объект — не ошибка.
	Delete(ctx context.Context, key string) error
	// Ping проверяет связность с бакетом.
	Ping(ctx context.Context) error
}

// Storage — хранилище с префиксом ключей. Nil-значение означает «S3 выключен».
type Storage struct {
	FileStore
	prefix string
}

// New оборачивает FileStore префиксом; пустой префикс — "hubtender/".
func New(fs FileStore, prefix string) *Storage {
	return &Storage{FileStore: fs, prefix: NormalizePrefix(prefix)}
}

// Enabled — S3 включён (безопасно на nil).
func (s *Storage) Enabled() bool { return s != nil && s.FileStore != nil }

// Prefix возвращает нормализованный префикс ключей.
func (s *Storage) Prefix() string {
	if s == nil {
		return ""
	}
	return s.prefix
}

// NewKey собирает ключ `<prefix><area>/<scope>/<uuid><ext>`.
func (s *Storage) NewKey(area, scope, fileName string) string {
	return BuildKey(s.Prefix(), area, scope, fileName, newID())
}

// NormalizePrefix: пусто → "hubtender/"; всегда без ведущего и с одним завершающим "/".
func NormalizePrefix(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return defaultPrefix
	}
	return p + "/"
}

// BuildKey собирает ключ из готового идентификатора (для тестов и backfill).
func BuildKey(prefix, area, scope, fileName, id string) string {
	return NormalizePrefix(prefix) + area + "/" + SafeScope(scope) + "/" + id + SafeExt(fileName)
}

// SafeScope делает scope (номер тендера, id объекта) безопасным для ключа:
// разрешены буквы, цифры, «-», «_», «.»; остальное кодируется в «_».
func SafeScope(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteString(unsafeScopeReplacement)
		}
	}
	out := b.String()
	if out == "" {
		return emptyScopeReplacement
	}
	return out
}

// SafeExt — расширение из имени файла: нижний регистр, ≤10 символов, только [a-z0-9].
func SafeExt(fileName string) string {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(fileName, `\`, "/")))
	if ext == "" || len(ext) > maxExtLen {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	if len(ext) == 1 {
		return ""
	}
	return ext
}

// ExtByMime — расширение по типу изображения/документа (для объектов без имени).
func ExtByMime(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/tiff":
		return ".tif"
	case "application/pdf":
		return ".pdf"
	}
	return ""
}

// newID — случайный идентификатор объекта в формате UUID v4 (без внешних зависимостей).
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("storage: crypto/rand: " + err.Error())
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
