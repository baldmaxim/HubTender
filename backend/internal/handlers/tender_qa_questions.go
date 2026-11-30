package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/services"
)

// ListQuestions handles GET /api/v1/tender-qa/{number}/questions.
func (h *TenderQAHandler) ListQuestions(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListQuestions(r.Context(), sess, services.QAListQuery{
		Status: q.Get("status"), Section: q.Get("section"), ResponsibleID: q.Get("responsible_id"),
		PackageID: q.Get("package_id"), Direction: q.Get("direction"), Query: q.Get("q"),
	})
	if err != nil {
		qaFail(w, r, err, "failed to list QA questions")
		return
	}
	qaJSON(w, r, http.StatusOK, items)
}

// GetQuestion handles GET /api/v1/tender-qa/{number}/questions/{qid}.
func (h *TenderQAHandler) GetQuestion(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	card, err := h.svc.GetQuestion(r.Context(), sess, chi.URLParam(r, "qid"))
	if err != nil {
		qaFail(w, r, err, "failed to load QA question")
		return
	}
	qaJSON(w, r, http.StatusOK, card)
}

// CreateQuestion handles POST /api/v1/tender-qa/{number}/questions.
func (h *TenderQAHandler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	item, err := h.svc.CreateQuestion(r.Context(), sess, raw)
	if err != nil {
		qaFail(w, r, err, "failed to create QA question")
		return
	}
	qaJSON(w, r, http.StatusCreated, item)
}

// questionMutation — общий каркас PATCH/actions/versions/decision.
func (h *TenderQAHandler) questionMutation(
	run func(h *TenderQAHandler, r *http.Request, sess *services.QASession, id string, raw map[string]json.RawMessage) (any, error),
	detail string, status int,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := h.qaOpen(w, r)
		if !ok {
			return
		}
		raw, ok := qaBody(w, r)
		if !ok {
			return
		}
		out, err := run(h, r, sess, chi.URLParam(r, "qid"), raw)
		if err != nil {
			qaFail(w, r, err, detail)
			return
		}
		qaJSON(w, r, status, out)
	}
}

// PatchQuestion handles PATCH /api/v1/tender-qa/{number}/questions/{qid}.
func (h *TenderQAHandler) PatchQuestion() http.HandlerFunc {
	return h.questionMutation(func(h *TenderQAHandler, r *http.Request, s *services.QASession, id string, raw map[string]json.RawMessage) (any, error) {
		return h.svc.PatchQuestion(r.Context(), s, id, raw)
	}, "failed to update QA question", http.StatusOK)
}

// QuestionAction handles POST /api/v1/tender-qa/{number}/questions/{qid}/actions.
func (h *TenderQAHandler) QuestionAction() http.HandlerFunc {
	return h.questionMutation(func(h *TenderQAHandler, r *http.Request, s *services.QASession, id string, raw map[string]json.RawMessage) (any, error) {
		return h.svc.QuestionAction(r.Context(), s, id, raw)
	}, "failed to apply QA question action", http.StatusOK)
}

// NewQuestionVersion handles POST /api/v1/tender-qa/{number}/questions/{qid}/versions.
func (h *TenderQAHandler) NewQuestionVersion() http.HandlerFunc {
	return h.questionMutation(func(h *TenderQAHandler, r *http.Request, s *services.QASession, id string, raw map[string]json.RawMessage) (any, error) {
		return h.svc.NewQuestionVersion(r.Context(), s, id, raw)
	}, "failed to create QA question version", http.StatusCreated)
}

// UpdateDecision handles PATCH /api/v1/tender-qa/{number}/questions/{qid}/decision.
func (h *TenderQAHandler) UpdateDecision() http.HandlerFunc {
	return h.questionMutation(func(h *TenderQAHandler, r *http.Request, s *services.QASession, id string, raw map[string]json.RawMessage) (any, error) {
		return h.svc.UpdateDecision(r.Context(), s, id, raw)
	}, "failed to update QA decision", http.StatusOK)
}
