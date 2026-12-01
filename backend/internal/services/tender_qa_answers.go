package services

import (
	"context"
	"encoding/json"

	"github.com/su10/hubtender/backend/internal/repository"
)

// AddManualAnswer вносит ответ заказчика вручную (только координатор; участнику — 403).
// Тело: {"text": string}, обязательный, до qaMaxText символов.
func (s *TenderQAService) AddManualAnswer(ctx context.Context, sess *QASession, questionID string, raw map[string]json.RawMessage) (*repository.QAAnswer, error) {
	if err := sess.requireCoordinator(); err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, map[string]qaFieldSpec{"text": {Kind: qaKTextReq, Max: qaMaxText}})
	if err != nil {
		return nil, err
	}
	text, ok := fields["text"].(string)
	if !ok {
		return nil, qaValidation("Поле text обязательно")
	}
	return s.repo.AddManualAnswer(ctx, sess.TenderNumber, questionID, sess.Actor.UserID, text)
}
