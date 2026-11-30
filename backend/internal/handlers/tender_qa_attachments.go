package handlers

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// Лимиты загрузки: файл ≤ 15 МБ, всё тело ≤ 16 МБ (multipart-обёртка и поля).
const maxQAAttachmentBodyBytes = 16 << 20

// UploadAttachment handles POST /api/v1/tender-qa/{number}/attachments (multipart/form-data:
// owner_type, owner_id, is_external, file).
func (h *TenderQAHandler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxQAAttachmentBodyBytes)
	if err := r.ParseMultipartForm(maxQAAttachmentBodyBytes + 1<<20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			qaFail(w, r, repository.NewQAError(repository.QACodeTooLarge, "Тело запроса больше 16 МБ"), "")
			return
		}
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Не удалось разобрать multipart-запрос", nil).Render(w)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll() //nolint:errcheck
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Поле file обязательно", nil).Render(w)
		return
	}
	defer file.Close() //nolint:errcheck
	data, err := io.ReadAll(io.LimitReader(file, services.QAMaxAttachmentBytes+1))
	if err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Не удалось прочитать поле file", nil).Render(w)
		return
	}
	external, _ := strconv.ParseBool(r.FormValue("is_external"))
	meta, err := h.svc.UploadAttachment(r.Context(), sess, services.QAUploadInput{
		OwnerType: r.FormValue("owner_type"), OwnerID: r.FormValue("owner_id"),
		IsExternal: external, FileName: header.Filename, Data: data,
	})
	if err != nil {
		qaFail(w, r, err, "failed to upload QA attachment")
		return
	}
	qaJSON(w, r, http.StatusCreated, meta)
}

// DownloadAttachment handles GET /api/v1/tender-qa/{number}/attachments/{aid}[?disposition=inline].
// Доступ проверяется по тендеру вложения; байты отдаются как attachment с nosniff.
// inline — только для png/jpeg/gif/webp; прочие типы уходят как octet-stream.
func (h *TenderQAHandler) DownloadAttachment(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	f, err := h.svc.DownloadAttachment(r.Context(), sess, chi.URLParam(r, "aid"))
	if err != nil {
		qaFail(w, r, err, "failed to read QA attachment")
		return
	}
	inline := f.Inline && r.URL.Query().Get("disposition") == "inline"
	contentType, disposition := "application/octet-stream", "attachment"
	if f.Inline {
		contentType = f.Mime
	}
	if inline {
		disposition = "inline"
	}
	etag := `"` + f.SHA256 + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body, err := openFileBody(r, f.Content, f.Open)
	if err != nil {
		qaFail(w, r, err, "failed to read QA attachment")
		return
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", contentDispositionHeader(disposition, f.FileName))
	body.send(w)
}

// DeleteAttachment handles DELETE /api/v1/tender-qa/{number}/attachments/{aid}.
func (h *TenderQAHandler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteAttachment(r.Context(), sess, chi.URLParam(r, "aid")); err != nil {
		qaFail(w, r, err, "failed to delete QA attachment")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
