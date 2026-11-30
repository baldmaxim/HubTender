package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
	"github.com/su10/hubtender/backend/pkg/apierr"
)

// ListClarifications handles GET /api/v1/tender-qa/{number}/clarifications.
func (h *TenderQAHandler) ListClarifications(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	rows, err := h.svc.ListClarifications(r.Context(), sess, services.QAClarificationQuery{
		Kind: q.Get("kind"), ExecStatus: q.Get("exec_status"), Query: q.Get("q"),
	})
	if err != nil {
		qaFail(w, r, err, "failed to list QA clarifications")
		return
	}
	qaJSON(w, r, http.StatusOK, rows)
}

// CreateClarification handles POST /api/v1/tender-qa/{number}/clarifications.
func (h *TenderQAHandler) CreateClarification(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	c, err := h.svc.CreateClarification(r.Context(), sess, raw)
	if err != nil {
		qaFail(w, r, err, "failed to create QA clarification")
		return
	}
	qaJSON(w, r, http.StatusCreated, c)
}

// UpdateClarification handles PATCH /api/v1/tender-qa/{number}/clarifications/{cid}.
func (h *TenderQAHandler) UpdateClarification(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	c, err := h.svc.UpdateClarification(r.Context(), sess, chi.URLParam(r, "cid"), raw)
	if err != nil {
		qaFail(w, r, err, "failed to update QA clarification")
		return
	}
	qaJSON(w, r, http.StatusOK, c)
}

// DeleteClarification handles DELETE /api/v1/tender-qa/{number}/clarifications/{cid}[?row_version=N].
func (h *TenderQAHandler) DeleteClarification(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	rv := 0
	if s := r.URL.Query().Get("row_version"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			apierr.TenderQA(http.StatusUnprocessableEntity, repository.QACodeValidation, "Параметр row_version: целое число ≥ 1", nil).Render(w)
			return
		}
		rv = n
	}
	if err := h.svc.DeleteClarification(r.Context(), sess, chi.URLParam(r, "cid"), rv); err != nil {
		qaFail(w, r, err, "failed to delete QA clarification")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// ReplaceClarificationLinks handles PUT /api/v1/tender-qa/{number}/clarifications/{cid}/links.
func (h *TenderQAHandler) ReplaceClarificationLinks(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	var body struct {
		Links []struct {
			QuestionID string `json:"question_id"`
			AnswerID   string `json:"answer_id"`
		} `json:"links"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQAJSONBody)).Decode(&body); err != nil {
		apierr.TenderQA(http.StatusBadRequest, repository.QACodeBadRequest, "Некорректное тело запроса", nil).Render(w)
		return
	}
	links := make([]repository.QAClarificationLinkInput, 0, len(body.Links))
	for _, l := range body.Links {
		links = append(links, repository.QAClarificationLinkInput{QuestionID: l.QuestionID, AnswerID: l.AnswerID})
	}
	c, err := h.svc.ReplaceClarificationLinks(r.Context(), sess, chi.URLParam(r, "cid"), links)
	if err != nil {
		qaFail(w, r, err, "failed to replace QA clarification links")
		return
	}
	qaJSON(w, r, http.StatusOK, c)
}

// CreateQuestionFromClarification handles POST /api/v1/tender-qa/{number}/clarifications/{cid}/question.
// Ответ: {data: {question, clarification}}.
func (h *TenderQAHandler) CreateQuestionFromClarification(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	q, c, err := h.svc.CreateQuestionFromClarification(r.Context(), sess, chi.URLParam(r, "cid"), raw)
	if err != nil {
		qaFail(w, r, err, "failed to create QA question from clarification")
		return
	}
	qaJSON(w, r, http.StatusCreated, map[string]any{"question": q, "clarification": c})
}
