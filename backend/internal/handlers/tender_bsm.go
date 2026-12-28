package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// tenderBsmServicer is the interface TenderBsmHandler depends on.
type tenderBsmServicer interface {
	List(ctx context.Context, tenderID string) ([]repository.TenderBsmItem, error)
	Refresh(ctx context.Context, tenderID string, in services.TenderBsmRefreshInput) (*repository.TenderBsmRefreshResult, error)
	Import(ctx context.Context, tenderID string, in services.TenderBsmImportInput) (*repository.TenderBsmImportResult, error)
	Create(ctx context.Context, tenderID string, in services.TenderBsmCreateInput) (*repository.TenderBsmItem, error)
	Update(ctx context.Context, tenderID, itemID string, in services.TenderBsmUpdateInput) (*repository.TenderBsmItem, error)
	Delete(ctx context.Context, tenderID string, ids []string) (int, error)
	KPLinks(ctx context.Context, p services.QAPrincipal, tenderID string) (*services.TenderBsmKPLinks, error)
}

// TenderBsmHandler serves /api/v1/tenders/{id}/bsm*.
type TenderBsmHandler struct {
	svc tenderBsmServicer
}

// NewTenderBsmHandler creates a TenderBsmHandler.
func NewTenderBsmHandler(svc tenderBsmServicer) *TenderBsmHandler {
	return &TenderBsmHandler{svc: svc}
}

// tenderBsmTenderID достаёт {id} и проверяет UUID (иначе Postgres ответил бы 22P02 → 500).
func tenderBsmTenderID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !services.IsTenderBsmUUID(id) {
		apierr.BadRequest("Некорректный идентификатор тендера").Render(w)
		return "", false
	}
	return id, true
}

// renderErr переводит ошибки сервиса в ответы.
func (h *TenderBsmHandler) renderErr(w http.ResponseWriter, r *http.Request, err error, detail string) {
	var verr *services.TenderBsmValidationError
	switch {
	case errors.As(err, &verr):
		apierr.BadRequest(verr.Message).Render(w)
	case errors.Is(err, repository.ErrTenderBsmCostNotFound):
		apierr.BadRequest("Затрата не найдена").Render(w)
	case errors.Is(err, repository.ErrTenderBsmKPFileNotInTender):
		apierr.BadRequest("Файл КП не относится к этому тендеру").Render(w)
	case errors.Is(err, repository.ErrTenderBsmTenderNotFound):
		apierr.NotFound("Тендер не найден").Render(w)
	case errors.Is(err, repository.ErrTenderBsmItemNotFound):
		apierr.NotFound("Строка БСМ не найдена").Render(w)
	default:
		apierr.InternalFromErr(w, r, err, detail)
	}
}

// List handles GET /api/v1/tenders/{id}/bsm.
func (h *TenderBsmHandler) List(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), tenderID)
	if err != nil {
		h.renderErr(w, r, err, "failed to load bsm")
		return
	}
	if items == nil {
		items = []repository.TenderBsmItem{}
	}
	renderJSON(w, r, http.StatusOK, dataEnvelope{Data: map[string]any{"items": items}})
}

// Refresh handles POST /api/v1/tenders/{id}/bsm/refresh.
func (h *TenderBsmHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	// Пустое тело — не ошибка JSON: область не выбрана, ответит валидатор (400).
	var in services.TenderBsmRefreshInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		apierr.BadRequest("invalid JSON body").Render(w)
		return
	}
	res, err := h.svc.Refresh(r.Context(), tenderID, in)
	if err != nil {
		h.renderErr(w, r, err, "failed to refresh bsm")
		return
	}
	if res.Items == nil {
		res.Items = []repository.TenderBsmItem{}
	}
	renderJSON(w, r, http.StatusOK, dataEnvelope{Data: res})
}

// Import handles POST /api/v1/tenders/{id}/bsm/import.
func (h *TenderBsmHandler) Import(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	var in services.TenderBsmImportInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierr.BadRequest("invalid JSON body").Render(w)
		return
	}
	res, err := h.svc.Import(r.Context(), tenderID, in)
	if err != nil {
		h.renderErr(w, r, err, "failed to import bsm")
		return
	}
	if res.Items == nil {
		res.Items = []repository.TenderBsmItem{}
	}
	renderJSON(w, r, http.StatusOK, dataEnvelope{Data: res})
}

// CreateItem handles POST /api/v1/tenders/{id}/bsm/items.
func (h *TenderBsmHandler) CreateItem(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	var in services.TenderBsmCreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierr.BadRequest("invalid JSON body").Render(w)
		return
	}
	item, err := h.svc.Create(r.Context(), tenderID, in)
	if err != nil {
		h.renderErr(w, r, err, "failed to create bsm item")
		return
	}
	renderJSON(w, r, http.StatusCreated, dataEnvelope{Data: item})
}

// UpdateItem handles PATCH /api/v1/tenders/{id}/bsm/items/{itemId}.
func (h *TenderBsmHandler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	itemID := chi.URLParam(r, "itemId")
	if !services.IsTenderBsmUUID(itemID) {
		apierr.BadRequest("Некорректный идентификатор строки").Render(w)
		return
	}
	var in services.TenderBsmUpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierr.BadRequest("invalid JSON body").Render(w)
		return
	}
	item, err := h.svc.Update(r.Context(), tenderID, itemID, in)
	if err != nil {
		h.renderErr(w, r, err, "failed to update bsm item")
		return
	}
	renderJSON(w, r, http.StatusOK, dataEnvelope{Data: item})
}

// DeleteItems handles POST /api/v1/tenders/{id}/bsm/items/delete.
func (h *TenderBsmHandler) DeleteItems(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierr.BadRequest("invalid JSON body").Render(w)
		return
	}
	n, err := h.svc.Delete(r.Context(), tenderID, in.IDs)
	if err != nil {
		h.renderErr(w, r, err, "failed to delete bsm items")
		return
	}
	renderJSON(w, r, http.StatusOK, dataEnvelope{Data: map[string]int{"deleted": n}})
}

// KPLinks handles POST /api/v1/tenders/{id}/bsm/kp-links: новые 90-дневные внешние ссылки
// на файлы КП строк БСМ. Ответ — голый {"links":[…],"quote_links":[…]}, как у «КП тендера».
func (h *TenderBsmHandler) KPLinks(w http.ResponseWriter, r *http.Request) {
	tenderID, ok := tenderBsmTenderID(w, r)
	if !ok {
		return
	}
	p, ok := qaPrincipal(w, r)
	if !ok {
		return
	}
	out, err := h.svc.KPLinks(r.Context(), p, tenderID)
	if err != nil {
		var ke *services.KPError
		var qe *repository.QAError
		if errors.As(err, &ke) || errors.As(err, &qe) {
			kpFail(w, r, err, "failed to create bsm kp links")
			return
		}
		h.renderErr(w, r, err, "failed to create bsm kp links")
		return
	}
	if out == nil {
		out = &services.TenderBsmKPLinks{}
	}
	if out.Links == nil {
		out.Links = []services.TenderBsmKPLink{}
	}
	if out.QuoteLinks == nil {
		out.QuoteLinks = []services.TenderBsmKPQuoteLink{}
	}
	kpJSON(w, r, http.StatusOK, out)
}
