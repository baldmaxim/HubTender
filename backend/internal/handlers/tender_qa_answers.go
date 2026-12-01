package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// AddManualAnswer handles POST /api/v1/tender-qa/{number}/questions/{qid}/answers.
func (h *TenderQAHandler) AddManualAnswer(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.qaOpen(w, r)
	if !ok {
		return
	}
	raw, ok := qaBody(w, r)
	if !ok {
		return
	}
	answer, err := h.svc.AddManualAnswer(r.Context(), sess, chi.URLParam(r, "qid"), raw)
	if err != nil {
		qaFail(w, r, err, "failed to add manual QA answer")
		return
	}
	qaJSON(w, r, http.StatusCreated, answer)
}
