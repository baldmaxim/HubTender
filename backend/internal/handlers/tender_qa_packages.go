package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/services"
)

// Пакеты вопросов для заказчика (координатор): docs/TENDER_QA.md §3–§4.

const qaXlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// ListPackages handles GET /api/v1/tender-qa/{number}/packages.
func (h *TenderQAHandler) ListPackages(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListPackages(r.Context(), sess)
	if err != nil {
		qaFail(w, r, err, "failed to list QA packages")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// PackageCandidates handles GET /api/v1/tender-qa/{number}/packages/candidates.
func (h *TenderQAHandler) PackageCandidates(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	out, err := h.svc.PackageCandidates(r.Context(), sess)
	if err != nil {
		qaFail(w, r, err, "failed to list QA package candidates")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// FormPackage handles POST /api/v1/tender-qa/{number}/packages.
func (h *TenderQAHandler) FormPackage(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req services.QAPackageFormRequest
	if !qaDecode(w, r, &req) {
		return
	}
	pkg, err := h.svc.FormPackage(r.Context(), sess, req)
	if err != nil {
		qaFail(w, r, err, "failed to form QA package")
		return
	}
	qaJSON(w, r, http.StatusCreated, pkg)
}

// GetPackage handles GET /api/v1/tender-qa/{number}/packages/{pid}.
func (h *TenderQAHandler) GetPackage(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	pkg, err := h.svc.GetPackage(r.Context(), sess, chi.URLParam(r, "pid"))
	if err != nil {
		qaFail(w, r, err, "failed to read QA package")
		return
	}
	qaJSON(w, r, http.StatusOK, pkg)
}

// DownloadPackageFile handles GET /api/v1/tender-qa/{number}/packages/{pid}/file:
// те же байты, что при формировании; ETag — sha256 файла.
func (h *TenderQAHandler) DownloadPackageFile(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	f, err := h.svc.PackageFile(r.Context(), sess, chi.URLParam(r, "pid"))
	if err != nil {
		qaFail(w, r, err, "failed to read QA package file")
		return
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
		qaFail(w, r, err, "failed to read QA package file")
		return
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", qaXlsxContentType)
	w.Header().Set("Content-Disposition", contentDispositionHeader("attachment", f.Name))
	body.send(w)
}

// DownloadFullForm handles GET /api/v1/tender-qa/{number}/form: полная форма для заказчика
// (все вопросы с текущими ответами), собирается на лету; только чтение, любой участник раздела.
func (h *TenderQAHandler) DownloadFullForm(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	f, err := h.svc.FullForm(r.Context(), sess)
	if err != nil {
		qaFail(w, r, err, "failed to build QA full form")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", qaXlsxContentType)
	w.Header().Set("Content-Disposition", contentDispositionHeader("attachment", f.Name))
	_, _ = w.Write(f.Content)
}

// SendPackage handles POST /api/v1/tender-qa/{number}/packages/{pid}/send.
func (h *TenderQAHandler) SendPackage(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req services.QAPackageSendRequest
	if !qaDecode(w, r, &req) {
		return
	}
	pkg, err := h.svc.SendPackage(r.Context(), sess, chi.URLParam(r, "pid"), req)
	if err != nil {
		qaFail(w, r, err, "failed to send QA package")
		return
	}
	qaJSON(w, r, http.StatusOK, pkg)
}

// CancelPackage handles POST /api/v1/tender-qa/{number}/packages/{pid}/cancel.
func (h *TenderQAHandler) CancelPackage(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var req services.QAPackageCancelRequest
	if !qaDecode(w, r, &req) {
		return
	}
	pkg, err := h.svc.CancelPackage(r.Context(), sess, chi.URLParam(r, "pid"), req)
	if err != nil {
		qaFail(w, r, err, "failed to cancel QA package")
		return
	}
	qaJSON(w, r, http.StatusOK, pkg)
}
