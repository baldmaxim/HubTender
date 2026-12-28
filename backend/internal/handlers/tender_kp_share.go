package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"

	"github.com/su10/hubtender/backend/internal/services"
)

// Внешние ссылки на файлы КП (docs/TENDER_KP.md, «Внешние ссылки»):
// управление — под авторизацией (/api/v1/tender-kp/{number}/files/{id}/share-links;
// постоянные ссылки всех файлов тендера — /api/v1/tender-kp/{number}/share-links),
// открытие — публично (/api/v1/public/kp-share/{token}, без входа в портал).

const (
	kpShareBodyLimit  = 1 << 10         // тело POST — крошечный JSON
	kpShareLogTimeout = 5 * time.Second // запись открытия не зависит от обрыва клиента
)

type kpShareCreateReq struct {
	TTLDays int `json:"ttl_days"`
}

// ShareCreate handles POST /api/v1/tender-kp/{number}/files/{id}/share-links.
func (h *TenderKPHandler) ShareCreate(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	var req kpShareCreateReq
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, kpShareBodyLimit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		kpFail(w, r, services.BadRequestError("Ожидается JSON {\"ttl_days\": 0|1|7|30|90}"), "")
		return
	}
	out, err := h.svc.CreateShareLink(r.Context(), sess, chi.URLParam(r, "id"), req.TTLDays)
	if err != nil {
		kpFail(w, r, err, "failed to create KP share link")
		return
	}
	kpJSON(w, r, http.StatusCreated, out)
}

// ShareEnsure handles POST /api/v1/tender-kp/{number}/share-links (без тела): постоянные
// ссылки всех файлов тендера, недостающие создаются.
func (h *TenderKPHandler) ShareEnsure(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	out, err := h.svc.EnsureShareLinks(r.Context(), sess)
	if err != nil {
		kpFail(w, r, err, "failed to ensure KP share links")
		return
	}
	kpJSON(w, r, http.StatusOK, out)
}

// ShareList handles GET /api/v1/tender-kp/{number}/files/{id}/share-links.
func (h *TenderKPHandler) ShareList(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	out, err := h.svc.ListShareLinks(r.Context(), sess, chi.URLParam(r, "id"))
	if err != nil {
		kpFail(w, r, err, "failed to list KP share links")
		return
	}
	kpJSON(w, r, http.StatusOK, out)
}

// ShareRevoke handles DELETE /api/v1/tender-kp/{number}/files/{id}/share-links/{linkId}.
func (h *TenderKPHandler) ShareRevoke(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.open(w, r)
	if !ok {
		return
	}
	if err := h.svc.RevokeShareLink(r.Context(), sess, chi.URLParam(r, "id"), chi.URLParam(r, "linkId")); err != nil {
		kpFail(w, r, err, "failed to revoke KP share link")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// sharePlain — короткий текстовый ответ публичного маршрута (без JSON-кодов и внутренностей).
func sharePlain(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text)
}

// SharePublic handles GET|HEAD /api/v1/public/kp-share/{token} — БЕЗ авторизации.
// Неверный формат или неизвестный токен — 404; отозвана или истекла — 410. HEAD отдаёт только
// заголовки (S3 не открывается, открытие не журналируется).
func (h *TenderKPHandler) SharePublic(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
	hd.Set("X-Content-Type-Options", "nosniff")

	shared, err := h.svc.OpenShared(r.Context(), chi.URLParam(r, "token"))
	switch {
	case errors.Is(err, services.ErrKPShareNotFound):
		sharePlain(w, http.StatusNotFound, "Ссылка не найдена")
		return
	case errors.Is(err, services.ErrKPShareRevoked):
		sharePlain(w, http.StatusGone, "Ссылка отозвана")
		return
	case errors.Is(err, services.ErrKPShareExpired):
		sharePlain(w, http.StatusGone, "Срок действия ссылки истёк")
		return
	case err != nil:
		log.Error().Err(err).Msg("kp share: lookup failed")
		sharePlain(w, http.StatusInternalServerError, "Внутренняя ошибка")
		return
	}

	if r.Method == http.MethodHead {
		setKPFileHeaders(w, shared.File.KPFile, true)
		hd.Set("Content-Length", strconv.FormatInt(shared.File.SizeBytes, 10))
		w.WriteHeader(http.StatusOK)
		return
	}
	afterOpen := func() { h.recordShareOpen(r, shared.LinkID) }
	if err := sendKPFile(w, r, shared.File, true, nil, afterOpen); err != nil {
		if isStorageErr(err) {
			log.Error().Err(err).Str("link_id", shared.LinkID).Msg("kp share: file storage failure")
			sharePlain(w, http.StatusBadGateway, storageUnavailableMsg)
			return
		}
		log.Error().Err(err).Str("link_id", shared.LinkID).Msg("kp share: open file failed")
		sharePlain(w, http.StatusInternalServerError, "Внутренняя ошибка")
	}
}

// recordShareOpen журналирует открытие; ошибка только логируется — файл всё равно отдаётся.
func (h *TenderKPHandler) recordShareOpen(r *http.Request, linkID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), kpShareLogTimeout)
	defer cancel()
	if err := h.svc.RecordShareOpen(ctx, linkID, kpClientIP(r), r.UserAgent()); err != nil {
		log.Error().Err(err).Str("link_id", linkID).Msg("kp share: open log failed")
	}
}

// kpClientIP — адрес получателя: X-Real-IP (его ставит ingress), затем первый X-Forwarded-For,
// затем адрес соединения. Некорректные значения пропускаются. Общего экспортируемого хелпера
// в проекте нет (auth.clientIP и mcpauth.remoteIP приватны и с другим порядком).
func kpClientIP(r *http.Request) string {
	if raw := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(raw) != nil {
		return raw
	}
	if first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ","); net.ParseIP(strings.TrimSpace(first)) != nil {
		return strings.TrimSpace(first)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return ""
}
