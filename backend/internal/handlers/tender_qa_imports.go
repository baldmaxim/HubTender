package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// Импорт ответов заказчика (координатор): docs/TENDER_QA.md §3, §5–§7.

// UploadImportXlsx handles POST /api/v1/tender-qa/{number}/imports/xlsx (multipart, поле file ≤ 15 МБ).
func (h *TenderQAHandler) UploadImportXlsx(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	// Роль проверяется до чтения тела: не координатор не тратит память сервера.
	if !sess.Actor.IsCoordinator {
		qaFail(w, r, services.QAForbiddenError("Действие доступно только координатору"), "")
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
	out, err := h.svc.UploadImportXlsx(r.Context(), sess, header.Filename, data)
	if err != nil {
		qaFail(w, r, err, "failed to upload QA import")
		return
	}
	status := http.StatusCreated
	if out.Duplicate {
		status = http.StatusOK
	}
	qaJSON(w, r, status, out)
}

// CreateImportEmail handles POST /api/v1/tender-qa/{number}/imports/email.
func (h *TenderQAHandler) CreateImportEmail(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req services.QAImportEmailRequest
	if !qaDecode(w, r, &req) {
		return
	}
	out, err := h.svc.CreateImportEmail(r.Context(), sess, req)
	if err != nil {
		qaFail(w, r, err, "failed to create QA email import")
		return
	}
	status := http.StatusCreated
	if out.Duplicate {
		status = http.StatusOK
	}
	qaJSON(w, r, status, out)
}

// ListImports handles GET /api/v1/tender-qa/{number}/imports.
func (h *TenderQAHandler) ListImports(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListImports(r.Context(), sess)
	if err != nil {
		qaFail(w, r, err, "failed to list QA imports")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// GetImport handles GET /api/v1/tender-qa/{number}/imports/{sid}.
func (h *TenderQAHandler) GetImport(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetImport(r.Context(), sess, chi.URLParam(r, "sid"))
	if err != nil {
		qaFail(w, r, err, "failed to read QA import")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// ParseImport handles POST /api/v1/tender-qa/{number}/imports/{sid}/parse.
func (h *TenderQAHandler) ParseImport(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req services.QAImportParseRequest
	if !qaDecode(w, r, &req) {
		return
	}
	out, err := h.svc.ParseImport(r.Context(), sess, chi.URLParam(r, "sid"), req)
	if err != nil {
		qaFail(w, r, err, "failed to parse QA import")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// PatchImportRow handles PATCH /api/v1/tender-qa/{number}/imports/{sid}/rows/{rowId}.
func (h *TenderQAHandler) PatchImportRow(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	out, err := h.svc.PatchImportRow(r.Context(), sess, chi.URLParam(r, "sid"), chi.URLParam(r, "rowId"), raw)
	if err != nil {
		qaFail(w, r, err, "failed to update QA import row")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// ConfirmImportRows handles POST /api/v1/tender-qa/{number}/imports/{sid}/confirm.
func (h *TenderQAHandler) ConfirmImportRows(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req struct {
		RowIDs []string `json:"row_ids"`
	}
	if !qaDecode(w, r, &req) {
		return
	}
	out, err := h.svc.ConfirmImportRows(r.Context(), sess, chi.URLParam(r, "sid"), req.RowIDs)
	if err != nil {
		qaFail(w, r, err, "failed to confirm QA import rows")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}
