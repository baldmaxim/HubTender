package services

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Операции над вопросами: список, карточка, создание, правка, действия, версии, решение.

var qaListStatuses = []string{
	repository.QAStatusDraft, repository.QAStatusReview, repository.QAStatusReady, repository.QAStatusSent,
	repository.QAStatusPartial, repository.QAStatusAnswered, repository.QAStatusClosed, repository.QAStatusWithdrawn,
}

// QAListQuery — сырые параметры фильтра списка.
type QAListQuery struct {
	Status        string // через запятую
	Section       string
	ResponsibleID string
	PackageID     string
	Direction     string
	Query         string
}

func (s *TenderQAService) relation(sess *QASession, f repository.QAQuestionFacts) QARelation {
	u := sess.Actor.UserID
	return QARelation{
		IsCoordinator: sess.Actor.IsCoordinator,
		IsAuthor:      f.Q.AuthorID != nil && *f.Q.AuthorID == u,
		IsResponsible: f.Q.ResponsibleID != nil && *f.Q.ResponsibleID == u,
	}
}

// ListQuestions — список вопросов тендера с фильтрами.
func (s *TenderQAService) ListQuestions(ctx context.Context, sess *QASession, q QAListQuery) ([]repository.QAQuestionItem, error) {
	f := repository.QAQuestionFilter{Section: QACleanText(q.Section), Query: QACleanText(q.Query)}
	for _, st := range strings.Split(q.Status, ",") {
		st = strings.TrimSpace(st)
		if st == "" {
			continue
		}
		if !qaInStatuses(st, qaListStatuses...) {
			return nil, qaValidation("Неизвестный статус %q", st)
		}
		f.Statuses = append(f.Statuses, st)
	}
	for _, id := range []struct{ name, val string }{{"responsible_id", q.ResponsibleID}, {"package_id", q.PackageID}} {
		if id.val != "" && !repository.IsQAUUID(id.val) {
			return nil, qaValidation("Параметр %s: ожидается UUID", id.name)
		}
	}
	f.ResponsibleID, f.PackageID = strings.ToLower(q.ResponsibleID), strings.ToLower(q.PackageID)
	if q.Direction != "" {
		if q.Direction != repository.QADirectionOutgoing && q.Direction != repository.QADirectionIncoming {
			return nil, qaValidation("Параметр direction: outgoing или incoming")
		}
		f.Direction = q.Direction
	}
	return s.repo.ListQuestions(ctx, sess.TenderNumber, f)
}

// GetQuestion — карточка вопроса.
func (s *TenderQAService) GetQuestion(ctx context.Context, sess *QASession, id string) (*repository.QAQuestionCard, error) {
	card, err := s.repo.GetQuestionCard(ctx, sess.TenderNumber, id)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, repository.NewQAError(repository.QACodeNotFound, "Вопрос не найден")
	}
	return card, nil
}

// CreateQuestion создаёт вопрос: черновик или (submit) сразу на проверку.
func (s *TenderQAService) CreateQuestion(ctx context.Context, sess *QASession, raw map[string]json.RawMessage) (*repository.QAQuestionItem, error) {
	spec := qaSpecWithout(qaQuestionFieldSpec)
	spec["direction"] = qaFieldSpec{Kind: qaKEnum, Enum: []string{repository.QADirectionOutgoing, repository.QADirectionIncoming}}
	spec["submit"] = qaFieldSpec{Kind: qaKBool}
	fields, err := parseQAFields(raw, spec)
	if err != nil {
		return nil, err
	}
	text, ok := fields["text"].(string)
	if !ok {
		return nil, qaValidation("Поле text обязательно")
	}
	in := repository.QAQuestionCreate{
		Direction: repository.QADirectionOutgoing,
		Status:    repository.QAStatusDraft,
		Text:      text,
		Fields:    fields,
	}
	if d, ok := fields["direction"].(string); ok {
		in.Direction = d
	}
	if sub, _ := fields["submit"].(bool); sub {
		in.Status = repository.QAStatusReview
	}
	delete(fields, "text")
	delete(fields, "direction")
	delete(fields, "submit")
	return s.repo.CreateQuestion(ctx, sess.TenderNumber, sess.Actor.UserID, in)
}

// PatchQuestion правит поля вопроса (правила §2).
func (s *TenderQAService) PatchQuestion(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAQuestionItem, error) {
	rv, err := ParseQARowVersion(raw)
	if err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, qaQuestionFieldSpec)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, qaValidation("Нет полей для изменения")
	}
	var touchExt, touchInt bool
	for k := range fields {
		if qaExternalFields[k] {
			touchExt = true
		} else {
			touchInt = true
		}
	}
	return s.repo.MutateQuestion(ctx, sess.TenderNumber, id, sess.Actor.UserID, rv, func(f repository.QAQuestionFacts) (*repository.QAQuestionMutation, error) {
		toReview, e := QAEdit(QAEditInput{
			Status: f.Q.Status, Rel: s.relation(sess, f), TouchExternal: touchExt, TouchInternal: touchInt,
			FormedInPackage: f.FormedInPackage,
		})
		if e != nil {
			return nil, e
		}
		m := &repository.QAQuestionMutation{Set: map[string]any{}, VersionSet: map[string]any{}}
		for k, v := range fields {
			switch {
			case k == "text":
				m.VersionSet[k] = v
			case qaExternalFields[k]:
				m.Set[k] = v
				m.VersionSet[k] = v
			default:
				m.Set[k] = v
			}
		}
		details := map[string]any{"fields": qaFieldNames(fields)}
		if toReview {
			m.Set["status"] = repository.QAStatusReview
			details["status"] = map[string]any{"from": f.Q.Status, "to": repository.QAStatusReview}
		}
		m.Audits = []repository.QAAuditSpec{{Action: "question.update", Details: details}}
		return m, nil
	})
}

// QuestionAction выполняет действие над статусом (submit, approve, return, withdraw, close, reopen).
func (s *TenderQAService) QuestionAction(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAQuestionItem, error) {
	rv, err := ParseQARowVersion(raw)
	if err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, map[string]qaFieldSpec{
		"action": {Kind: qaKEnum, Enum: []string{"submit", "approve", "return", "withdraw", "close", "reopen"}},
		"reason": {Kind: qaKText, Max: 2000},
	})
	if err != nil {
		return nil, err
	}
	action, ok := fields["action"].(string)
	if !ok {
		return nil, qaValidation("Поле action обязательно")
	}
	reason, _ := fields["reason"].(string)
	user := sess.Actor.UserID
	return s.repo.MutateQuestion(ctx, sess.TenderNumber, id, user, rv, func(f repository.QAQuestionFacts) (*repository.QAQuestionMutation, error) {
		to, e := QATransition(QATransitionInput{
			Action: QAAction(action), Status: f.Q.Status, Direction: f.Q.Direction, Rel: s.relation(sess, f),
			Reason: reason, LiveInPackage: f.LiveInPackage, FormedInPackage: f.FormedInPackage,
			HasAnswers:  f.HasAnswers,
			HasDecision: (f.Q.DecisionText != nil && strings.TrimSpace(*f.Q.DecisionText) != "") || f.Q.Acknowledged,
		})
		if e != nil {
			return nil, e
		}
		set := map[string]any{"status": to}
		switch QAAction(action) {
		case QAActionReturn:
			set["return_reason"] = reason
		case QAActionWithdraw:
			set["withdraw_reason"] = reason
		case QAActionClose:
			set["closed_at"], set["closed_by"] = repository.QANow, user
		case QAActionReopen:
			set["closed_at"], set["closed_by"] = nil, nil
		}
		details := map[string]any{"from": f.Q.Status, "to": to}
		if reason != "" {
			details["reason"] = reason
		}
		return &repository.QAQuestionMutation{Set: set, Audits: []repository.QAAuditSpec{{Action: "question." + action, Details: details}}}, nil
	})
}

// NewQuestionVersion создаёт версию current+1 отправленного вопроса; статус → review.
func (s *TenderQAService) NewQuestionVersion(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAQuestionItem, error) {
	rv, err := ParseQARowVersion(raw)
	if err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, qaVersionFieldSpec)
	if err != nil {
		return nil, err
	}
	if _, ok := fields["text"].(string); !ok {
		return nil, qaValidation("Поле text обязательно")
	}
	return s.repo.MutateQuestion(ctx, sess.TenderNumber, id, sess.Actor.UserID, rv, func(f repository.QAQuestionFacts) (*repository.QAQuestionMutation, error) {
		if e := QANewVersion(f.Q.Status, s.relation(sess, f)); e != nil {
			return nil, e
		}
		// Не переданные поля наследуются от текущей версии.
		next := map[string]any{
			"section": f.Q.Section, "doc_cipher": f.Q.DocCipher, "doc_sheet": f.Q.DocSheet,
			"basis": f.Q.Basis, "external_note": f.Q.ExternalNote,
		}
		for k, v := range next {
			if p, ok := v.(*string); ok && p != nil {
				next[k] = *p
			} else {
				next[k] = nil
			}
		}
		for k, v := range fields {
			next[k] = v
		}
		set := map[string]any{"status": repository.QAStatusReview}
		for _, k := range []string{"section", "doc_cipher", "doc_sheet", "basis", "external_note"} {
			set[k] = next[k]
		}
		return &repository.QAQuestionMutation{
			Set: set, NewVersion: next,
			Audits: []repository.QAAuditSpec{{Action: "question.version", Details: map[string]any{
				"version_no": f.Q.CurrentVersion + 1, "from": f.Q.Status, "to": repository.QAStatusReview,
			}}},
		}, nil
	})
}

// UpdateDecision меняет решение СУ-10, «принято к сведению» и «учтено в расчёте».
func (s *TenderQAService) UpdateDecision(ctx context.Context, sess *QASession, id string, raw map[string]json.RawMessage) (*repository.QAQuestionItem, error) {
	rv, err := ParseQARowVersion(raw)
	if err != nil {
		return nil, err
	}
	fields, err := parseQAFields(raw, qaDecisionFieldSpec)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, qaValidation("Нет полей для изменения")
	}
	user := sess.Actor.UserID
	return s.repo.MutateQuestion(ctx, sess.TenderNumber, id, user, rv, func(f repository.QAQuestionFacts) (*repository.QAQuestionMutation, error) {
		if e := QADecisionAllowed(f.Q.Status); e != nil {
			return nil, e
		}
		m := &repository.QAQuestionMutation{Set: map[string]any{}}
		_, hasText := fields["decision_text"]
		_, hasAck := fields["acknowledged"]
		if hasText || hasAck {
			text := ""
			if f.Q.DecisionText != nil {
				text = *f.Q.DecisionText
			}
			if v, ok := fields["decision_text"]; ok {
				m.Set["decision_text"] = v
				text, _ = v.(string)
			}
			ack := f.Q.Acknowledged
			if v, ok := fields["acknowledged"].(bool); ok {
				m.Set["acknowledged"] = v
				ack = v
			}
			if text != "" || ack {
				m.Set["decision_by"], m.Set["decision_at"] = user, repository.QANow
			} else {
				m.Set["decision_by"], m.Set["decision_at"] = nil, nil
			}
			m.Audits = append(m.Audits, repository.QAAuditSpec{Action: "question.decision", Details: map[string]any{
				"decision_changed": hasText, "acknowledged": ack,
			}})
		}
		_, hasAcc := fields["accounted_in_calc"]
		_, hasNote := fields["accounted_note"]
		if hasAcc || hasNote {
			if v, ok := fields["accounted_in_calc"].(bool); ok {
				m.Set["accounted_in_calc"] = v
				if v {
					m.Set["accounted_by"], m.Set["accounted_at"] = user, repository.QANow
				} else {
					m.Set["accounted_by"], m.Set["accounted_at"] = nil, nil
				}
			}
			if v, ok := fields["accounted_note"]; ok {
				m.Set["accounted_note"] = v
			}
			m.Audits = append(m.Audits, repository.QAAuditSpec{Action: "question.accounted", Details: map[string]any{
				"accounted_in_calc": fields["accounted_in_calc"],
			}})
		}
		return m, nil
	})
}
