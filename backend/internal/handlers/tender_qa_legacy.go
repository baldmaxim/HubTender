package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// Перенос Google Sheets (координатор): docs/TENDER_QA.md §3, §8.

type qaLegacyUpload struct {
	data     []byte
	fileName string
	options  string
}

// qaLegacyRead читает multipart: файл (≤ 15 МБ, тело ≤ 16 МБ) и поле options. Роль проверяется до чтения тела.
func (h *TenderQAHandler) qaLegacyRead(w http.ResponseWriter, r *http.Request) (*services.QASession, *qaLegacyUpload, bool) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return nil, nil, false
	}
	if !sess.Actor.IsCoordinator {
		qaFail(w, r, services.QAForbiddenError("Действие доступно только координатору"), "")
		return nil, nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxQAAttachmentBodyBytes)
	if err := r.ParseMultipartForm(maxQAAttachmentBodyBytes + 1<<20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			qaFail(w, r, repository.NewQAError(repository.QACodeTooLarge, "Тело запроса больше 16 МБ"), "")
			return nil, nil, false
		}
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Не удалось разобрать multipart-запрос", nil).Render(w)
		return nil, nil, false
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll() //nolint:errcheck
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Поле file обязательно", nil).Render(w)
		return nil, nil, false
	}
	defer file.Close() //nolint:errcheck
	data, err := io.ReadAll(io.LimitReader(file, services.QAMaxAttachmentBytes+1))
	if err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Не удалось прочитать поле file", nil).Render(w)
		return nil, nil, false
	}
	up := &qaLegacyUpload{data: data, fileName: header.Filename}
	if r.MultipartForm != nil {
		if v := r.MultipartForm.Value["options"]; len(v) > 0 {
			up.options = v[0]
		}
	}
	return sess, up, true
}

// LegacyPreview handles POST /api/v1/tender-qa/{number}/legacy/preview.
func (h *TenderQAHandler) LegacyPreview(w http.ResponseWriter, r *http.Request) {
	sess, up, ok := h.qaLegacyRead(w, r)
	if !ok {
		return
	}
	out, err := h.svc.LegacyPreview(r.Context(), sess, up.data)
	if err != nil {
		qaFail(w, r, err, "failed to preview QA legacy import")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}

// LegacyApply handles POST /api/v1/tender-qa/{number}/legacy/apply (поле options — JSON).
func (h *TenderQAHandler) LegacyApply(w http.ResponseWriter, r *http.Request) {
	sess, up, ok := h.qaLegacyRead(w, r)
	if !ok {
		return
	}
	var opts services.QALegacyOptions
	if strings.TrimSpace(up.options) == "" {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Поле options обязательно (JSON с expected_sha256)", nil).Render(w)
		return
	}
	if err := json.Unmarshal([]byte(up.options), &opts); err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Поле options: ожидается JSON-объект", nil).Render(w)
		return
	}
	out, err := h.svc.LegacyApply(r.Context(), sess, up.fileName, up.data, opts)
	if err != nil {
		qaFail(w, r, err, "failed to apply QA legacy import")
		return
	}
	qaJSON(w, r, http.StatusOK, out)
}
