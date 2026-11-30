package services

import (
	"context"
	"encoding/json"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Уточнения по ТЗ: любой участник создаёт и правит, удаляет автор или координатор.

// QAClarificationQuery — фильтры списка уточнений.
type QAClarificationQuery struct {
	Kind       string
	ExecStatus string
	Query      string
}

func (s *TenderQAService) ListClarifications(ctx context.Context, sess *QASession, q QAClarificationQuery) ([]repository.QAClarification, error) {
	if q.Kind != "" && q.Kind != "tz_edit" && q.Kind != "calc_check" {
		return nil, qaValidation("Параметр kind: tz_edit или calc_check")
	}
	if q.ExecStatus != "" && !qaInStatuses(q.ExecStatus, "open", "in_progress", "done", "not_needed") {
		return nil, qaValidation("Параметр exec_status недопустим")
	}
	return s.repo.ListClarifications(ctx, sess.TenderNumber, q.Kind, q.ExecStatus, QACleanText(q.Query))
}

func (s *TenderQAService) CreateClarification(ctx context.Context, sess *QASession, raw map[string]json.RawMessage) (*repository.QAClarification, error) {
	fields, err := parseQAFields(raw, qaClarificationFieldSpec)
	if err != nil {
		return nil, err
	}
	if _, ok := fields["kind"].(string); !ok {
		return nil, qaValidation("Поле kind обязательно")
	}
	if _, ok := fields["section"].(string); !ok {
		return nil, qaValidation("Поле section обязательно")
	}
	return s.repo.CreateClarification(ctx, sess.TenderNumber, sess.Actor.UserID, fields)
}

func (s *TenderQAService) UpdateClarification(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAClarification, error) {
	rv, err := ParseQARowVersion(raw)
	if err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, qaClarificationFieldSpec)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, qaValidation("Нет полей для изменения")
	}
	return s.repo.UpdateClarification(ctx, sess.TenderNumber, id, sess.Actor.UserID, rv, fields)
}

// DeleteClarification удаляет уточнение; rowVersion > 0 — проверить версию.
func (s *TenderQAService) DeleteClarification(ctx context.Context, sess *QASession, id string, rowVersion int) error {
	return s.repo.DeleteClarification(ctx, sess.TenderNumber, id, sess.Actor.UserID, rowVersion, func(createdBy string) error {
		if !sess.Actor.IsCoordinator && createdBy != sess.Actor.UserID {
			return QAForbiddenError("Удалить уточнение может автор или координатор")
		}
		return nil
	})
}

// ReplaceClarificationLinks заменяет связи уточнения с вопросами.
func (s *TenderQAService) ReplaceClarificationLinks(ctx context.Context, sess *QASession, id string, links []repository.QAClarificationLinkInput) (*repository.QAClarification, error) {
	if len(links) > 200 {
		return nil, qaValidation("Слишком много связей (максимум 200)")
	}
	return s.repo.ReplaceClarificationLinks(ctx, sess.TenderNumber, id, sess.Actor.UserID, links)
}

// CreateQuestionFromClarification создаёт вопрос-черновик и связывает его с уточнением.
func (s *TenderQAService) CreateQuestionFromClarification(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAQuestionItem, *repository.QAClarification, error) {
	fields, err := parseQAFields(raw, qaSpecWithout(qaQuestionFieldSpec, "parent_question_id"))
	if err != nil {
		return nil, nil, err
	}
	text, ok := fields["text"].(string)
	if !ok {
		return nil, nil, qaValidation("Поле text обязательно")
	}
	delete(fields, "text")
	return s.repo.CreateQuestionFromClarification(ctx, sess.TenderNumber, id, sess.Actor.UserID, repository.QAQuestionCreate{
		Direction: repository.QADirectionOutgoing, Status: repository.QAStatusDraft, Text: text, Fields: fields,
	})
}
