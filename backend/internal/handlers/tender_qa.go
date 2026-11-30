package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"

	"github.com/su10/hubtender/backend/internal/middleware"
	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// «Вопросы и уточнения» по тендеру. Все ответы — {data: …}; ошибки домена —
// apierr.TenderQA (RFC 7807 + code + error{code,message} + current при QA_CONFLICT).
// Кэш браузера отключён: данные общие и меняются другими участниками.

const maxQAJSONBody = 1 << 20 // 1 МБ: тексты до 32 000 символов × несколько полей

// TenderQAHandler обслуживает /api/v1/tender-qa/{number}/*.
type TenderQAHandler struct {
	svc *services.TenderQAService
}

// NewTenderQAHandler creates a TenderQAHandler.
func NewTenderQAHandler(svc *services.TenderQAService) *TenderQAHandler {
	return &TenderQAHandler{svc: svc}
}

// qaStatus — HTTP-статус по коду ошибки домена.
func qaStatus(code string) int {
	switch code {
	case repository.QACodeForbidden:
		return http.StatusForbidden
	case repository.QACodeNotFound, repository.QACodeNoTenderNumber:
		return http.StatusNotFound
	case repository.QACodeConflict, repository.QACodeLockedInPackage, repository.QACodeInvalidState, repository.QACodePackageConflict, repository.QACodeLegacyChanged:
		return http.StatusConflict
	case repository.QACodeValidation, repository.QACodeCloseNeedsDecision:
		return http.StatusUnprocessableEntity
	case repository.QACodeTooLarge:
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

// qaFail отвечает на ошибку: домен → apierr.TenderQA, остальное — 500.
func qaFail(w http.ResponseWriter, r *http.Request, err error, detail string) {
	var qe *repository.QAError
	if errors.As(err, &qe) {
		apierr.TenderQA(qaStatus(qe.Code), qe.Code, qe.Message, qe.Current).Render(w)
		return
	}
	if isStorageErr(err) {
		log.Error().Err(err).Str("op", detail).Msg("file storage failure")
		apierr.TenderQA(http.StatusBadGateway, qaCodeStorageUnavailable, storageUnavailableMsg, nil).Render(w)
		return
	}
	apierr.InternalFromErr(w, r, err, detail)
}

// qaCodeStorageUnavailable — код ошибки сбоя файлового хранилища (S3).
const qaCodeStorageUnavailable = "STORAGE_UNAVAILABLE"

// qaJSON пишет {data: v} без кэширования.
func qaJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := json.Marshal(dataEnvelope{Data: v})
	if err != nil {
		apierr.InternalFromErr(w, r, err, "response serialization failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// qaPrincipal берёт вызывающего из контекста; токены OAuth/MCP помечаются Delegated.
func qaPrincipal(w http.ResponseWriter, r *http.Request) (services.QAPrincipal, bool) {
	u := middleware.UserFromContext(r.Context())
	if u == nil || u.ID == "" {
		apierr.Unauthorized("authentication required").Render(w)
		return services.QAPrincipal{}, false
	}
	return services.QAPrincipal{UserID: u.ID, Delegated: u.ClientID != "" || len(u.Scopes) > 0}, true
}

// qaOpen проверяет доступ и номер тендера {number} из пути.
func (h *TenderQAHandler) qaOpen(w http.ResponseWriter, r *http.Request) (*services.QASession, bool) {
	p, ok := qaPrincipal(w, r)
	if !ok {
		return nil, false
	}
	sess, err := h.svc.Open(r.Context(), p, qaNumberParam(r))
	if err != nil {
		qaFail(w, r, err, "failed to open tender QA")
		return nil, false
	}
	return sess, true
}

// qaNumberParam — номер тендера из пути: URL-декодирован (chi отдаёт сегмент как
// есть из RawPath), обрезан по краям.
func qaNumberParam(r *http.Request) string {
	raw := chi.URLParam(r, "number")
	if r.URL.RawPath != "" {
		if dec, err := url.PathUnescape(raw); err == nil {
			raw = dec
		}
	}
	return repository.NormalizeQANumber(raw)
}

// qaDecode читает JSON-тело (≤ 1 МБ) в типизированную структуру.
func qaDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQAJSONBody)).Decode(v); err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Некорректное тело запроса: ожидается JSON-объект", nil).Render(w)
		return false
	}
	return true
}

// qaBody читает JSON-объект тела (≤ 1 МБ) как набор сырых полей.
func qaBody(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, bool) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQAJSONBody)).Decode(&raw); err != nil || raw == nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Некорректное тело запроса: ожидается JSON-объект", nil).Render(w)
		return nil, false
	}
	return raw, true
}

// Me handles GET /api/v1/tender-qa/{number}/me.
func (h *TenderQAHandler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := qaPrincipal(w, r)
	if !ok {
		return
	}
	me, err := h.svc.Me(r.Context(), p, qaNumberParam(r))
	if err != nil {
		qaFail(w, r, err, "failed to load QA access")
		return
	}
	qaJSON(w, r, http.StatusOK, me)
}

// RegistryAnchor handles GET /api/v1/tender-registry/{id}/qa-anchor.
func (h *TenderQAHandler) RegistryAnchor(w http.ResponseWriter, r *http.Request) {
	p, ok := qaPrincipal(w, r)
	if !ok {
		return
	}
	a, err := h.svc.RegistryAnchor(r.Context(), p, chi.URLParam(r, "id"))
	if err != nil {
		qaFail(w, r, err, "failed to resolve QA anchor")
		return
	}
	qaJSON(w, r, http.StatusOK, a)
}

// Users handles GET /api/v1/tender-qa/{number}/users.
func (h *TenderQAHandler) Users(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	users, err := h.svc.Users(r.Context(), sess)
	if err != nil {
		qaFail(w, r, err, "failed to list QA users")
		return
	}
	qaJSON(w, r, http.StatusOK, users)
}

// Positions handles GET /api/v1/tender-qa/{number}/positions?q=.
func (h *TenderQAHandler) Positions(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.Positions(r.Context(), sess, r.URL.Query().Get("q"))
	if err != nil {
		qaFail(w, r, err, "failed to search QA positions")
		return
	}
	qaJSON(w, r, http.StatusOK, rows)
}
