package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/internal/tenderkp"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// «КП тендера» (docs/TENDER_KP.md): /api/v1/tender-kp/{number}/files. Ответы успеха —
// голый JSON из контракта (без обёртки {data}); ошибки — apierr.TenderQA (code + error{code,message}).

const (
	kpBodySlack      = 1 << 20          // multipart-обёртка и поле folder сверх лимита файла
	kpMaxFolderField = 4 << 10          // поле folder читается с жёстким пределом
	kpTransferWindow = 30 * time.Minute // дедлайн чтения/записи тела для одного запроса
	kpStoreTimeout   = 15 * time.Minute // заливка в S3 и вставка строки
)

// TenderKPHandler обслуживает /api/v1/tender-kp/{number}/files*.
type TenderKPHandler struct {
	svc *services.TenderKPService
}

// NewTenderKPHandler creates a TenderKPHandler.
func NewTenderKPHandler(svc *services.TenderKPService) *TenderKPHandler {
	return &TenderKPHandler{svc: svc}
}

// Register подключает маршруты в аутентифицированную группу.
func (h *TenderKPHandler) Register(r chi.Router) {
	const base = "/api/v1/tender-kp/{number}/files"
	r.Get(base, h.List)
	r.Post(base, h.Upload)
	r.Get(base+"/{id}", h.Download)
	r.Delete(base+"/{id}", h.Delete)
	r.Post("/api/v1/tender-kp/{number}/share-links", h.ShareEnsure)
	r.Post(base+"/{id}/share-links", h.ShareCreate)
	r.Get(base+"/{id}/share-links", h.ShareList)
	r.Delete(base+"/{id}/share-links/{linkId}", h.ShareRevoke)
}

// RegisterPublic подключает публичные (БЕЗ авторизации) маршруты внешних ссылок на файлы КП:
// короткий /k/{token} (его отдаёт url ссылки) и запасной /api/v1/public/kp-share/{token}.
// Вызывать на корне роутера, вне группы с authMW.
func (h *TenderKPHandler) RegisterPublic(r chi.Router) {
	for _, path := range []string{"/k/{token}", "/api/v1/public/kp-share/{token}"} {
		r.Get(path, h.SharePublic)
		r.Head(path, h.SharePublic)
	}
}

// kpFail отвечает на ошибку: домен КП → TenderQA-тело; доступ, хранилище и прочее — как в QA.
func kpFail(w http.ResponseWriter, r *http.Request, err error, detail string) {
	var ke *services.KPError
	if errors.As(err, &ke) {
		apierr.TenderQA(ke.Status, ke.Code, ke.Message, nil).Render(w)
		return
	}
	qaFail(w, r, err, detail)
}

// kpJSON пишет голый JSON без кэширования.
func kpJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		apierr.InternalFromErr(w, r, err, "response serialization failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// open проверяет доступ и номер тендера {number}.
func (h *TenderKPHandler) open(w http.ResponseWriter, r *http.Request) (*services.QASession, bool) {
	p, ok := qaPrincipal(w, r)
	if !ok {
		return nil, false
	}
	sess, err := h.svc.Open(r.Context(), p, qaNumberParam(r))
	if err != nil {
		kpFail(w, r, err, "failed to open tender KP")
		return nil, false
	}
	return sess, true
}

// extendDeadlines продлевает серверные дедлайны чтения и записи на время передачи файла
// (глобально ReadTimeout 15 с и WriteTimeout 5 мин). Не поддерживается — молча пропускаем.
func extendDeadlines(w http.ResponseWriter, read, write bool) {
	rc := http.NewResponseController(w)
	until := time.Now().Add(kpTransferWindow)
	if read {
		_ = rc.SetReadDeadline(until)
	}
	if write {
		_ = rc.SetWriteDeadline(until)
	}
}

// List handles GET /api/v1/tender-kp/{number}/files.
func (h *TenderKPHandler) List(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	out, err := h.svc.List(r.Context(), sess)
	if err != nil {
		kpFail(w, r, err, "failed to list KP files")
		return
	}
	kpJSON(w, r, http.StatusOK, out)
}

func isBodyTooLarge(err error) bool {
	var tooBig *http.MaxBytesError
	return errors.As(err, &tooBig)
}

// readKPFolder читает первую часть multipart — поле folder (может быть пустым).
func readKPFolder(mr *multipart.Reader) (string, error) {
	part, err := mr.NextPart()
	if err != nil {
		if isBodyTooLarge(err) {
			return "", services.FileTooLargeError()
		}
		return "", services.BadRequestError("Ожидается multipart с полями folder и file")
	}
	defer part.Close() //nolint:errcheck
	if part.FormName() != "folder" {
		return "", services.BadRequestError("Первым должно идти поле folder, затем file")
	}
	raw, err := io.ReadAll(io.LimitReader(part, kpMaxFolderField+1))
	if err != nil {
		if isBodyTooLarge(err) {
			return "", services.FileTooLargeError()
		}
		return "", services.BadRequestError("Не удалось прочитать поле folder")
	}
	if len(raw) > kpMaxFolderField {
		return "", services.BadRequestError("Поле folder слишком длинное")
	}
	return string(raw), nil
}

// Upload handles POST /api/v1/tender-kp/{number}/files (multipart: folder, затем file).
// Файл не буферизуется в памяти: поток → временный файл (с sha256 и размером) → S3.
func (h *TenderKPHandler) Upload(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	if !h.svc.StorageEnabled() {
		kpFail(w, r, services.StorageDisabledError(), "")
		return
	}
	extendDeadlines(w, true, true)
	r.Body = http.MaxBytesReader(w, r.Body, services.KPMaxFileBytes+kpBodySlack)
	mr, err := r.MultipartReader()
	if err != nil {
		kpFail(w, r, services.BadRequestError("Ожидается multipart/form-data"), "")
		return
	}
	folderRaw, err := readKPFolder(mr)
	if err != nil {
		kpFail(w, r, err, "failed to read KP folder")
		return
	}
	part, err := mr.NextPart()
	if err != nil {
		if isBodyTooLarge(err) {
			kpFail(w, r, services.FileTooLargeError(), "")
			return
		}
		kpFail(w, r, services.BadRequestError("Поле file обязательно"), "")
		return
	}
	defer part.Close() //nolint:errcheck
	if part.FormName() != "file" || part.FileName() == "" {
		kpFail(w, r, services.BadRequestError("Поле file обязательно"), "")
		return
	}
	folder, fileName, err := services.KPNormalizeUpload(folderRaw, part.FileName())
	if err != nil {
		kpFail(w, r, err, "")
		return
	}
	mime := tenderkp.ResolveMime(part.Header.Get("Content-Type"), fileName)

	tmp, err := os.CreateTemp("", "kp-upload-*")
	if err != nil {
		apierr.InternalFromErr(w, r, err, "failed to create KP temp file")
		return
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(part, services.KPMaxFileBytes+1))
	if err != nil {
		if isBodyTooLarge(err) {
			kpFail(w, r, services.FileTooLargeError(), "")
			return
		}
		kpFail(w, r, services.BadRequestError("Не удалось принять файл"), "")
		return
	}
	if size > services.KPMaxFileBytes {
		kpFail(w, r, services.FileTooLargeError(), "")
		return
	}
	if size == 0 {
		kpFail(w, r, services.BadRequestError("Файл пустой"), "")
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		apierr.InternalFromErr(w, r, err, "failed to rewind KP temp file")
		return
	}
	// Заливка и вставка не зависят от обрыва клиента и общего 5-минутного таймаута запроса.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), kpStoreTimeout)
	defer cancel()
	f, err := h.svc.Upload(ctx, sess, services.KPUploadInput{
		Folder: folder, FileName: fileName, Mime: mime, Body: tmp, Size: size,
		SHA256: hex.EncodeToString(sum.Sum(nil)),
	})
	if err != nil {
		kpFail(w, r, err, "failed to upload KP file")
		return
	}
	kpJSON(w, r, http.StatusCreated, f)
}

// Download handles GET /api/v1/tender-kp/{number}/files/{id}[?inline=1].
// inline — только pdf и png/jpeg/gif/webp; прочие типы всегда attachment + octet-stream.
func (h *TenderKPHandler) Download(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	f, err := h.svc.Download(r.Context(), sess, chi.URLParam(r, "id"))
	if err != nil {
		kpFail(w, r, err, "failed to read KP file")
		return
	}
	wantInline := false
	if q := r.URL.Query().Get("inline"); q == "1" || q == "true" {
		wantInline = true
	}
	etag := `"` + f.SHA256 + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	extra := map[string]string{"ETag": etag, "Cache-Control": "private, no-cache"}
	if err := sendKPFile(w, r, f, wantInline, extra, nil); err != nil {
		kpFail(w, r, err, "failed to read KP file")
	}
}

// kpFileDelivery выбирает Content-Type и disposition: inline — только pdf и png/jpeg/gif/webp
// (tenderkp.InlineMimes) и только по запросу; прочие типы — attachment + octet-stream.
func kpFileDelivery(mime string, wantInline bool) (contentType, disposition string) {
	contentType, disposition = "application/octet-stream", "attachment"
	if tenderkp.InlineMimes[mime] {
		contentType = mime
		if wantInline {
			disposition = "inline"
		}
	}
	return contentType, disposition
}

// setKPFileHeaders выставляет заголовки отдачи файла: nosniff, CSP sandbox, тип и имя.
func setKPFileHeaders(w http.ResponseWriter, f repository.KPFile, wantInline bool) {
	contentType, disposition := kpFileDelivery(f.Mime, wantInline)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", contentDispositionHeader(disposition, f.FileName))
}

// sendKPFile стримит файл из S3. Ошибка открытия возвращается до записи заголовков (клиент
// получает чистый ответ об ошибке). extra — дополнительные заголовки (кэш, ETag); afterOpen —
// вызывается после успешного открытия, перед отправкой (журнал открытий).
func sendKPFile(w http.ResponseWriter, r *http.Request, f *repository.KPFileContent, wantInline bool, extra map[string]string, afterOpen func()) error {
	body, err := openFileBody(r, nil, f.Open)
	if err != nil {
		return err
	}
	if afterOpen != nil {
		afterOpen()
	}
	for k, v := range extra {
		w.Header().Set(k, v)
	}
	extendDeadlines(w, false, true)
	setKPFileHeaders(w, f.KPFile, wantInline)
	body.send(w)
	return nil
}

// Delete handles DELETE /api/v1/tender-kp/{number}/files/{id}.
func (h *TenderKPHandler) Delete(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), sess, chi.URLParam(r, "id")); err != nil {
		kpFail(w, r, err, "failed to delete KP file")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
