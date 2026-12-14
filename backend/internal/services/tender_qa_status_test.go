package services

import (
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

var (
	relCoord  = QARelation{IsCoordinator: true}
	relAuthor = QARelation{IsAuthor: true}
	relResp   = QARelation{IsResponsible: true}
	relOther  = QARelation{}
)

func TestQATransition(t *testing.T) {
	type tc struct {
		name   string
		in     QATransitionInput
		want   string // новый статус
		errKey string // код ошибки; "" — без ошибки
	}
	decided := true
	cases := []tc{
		// submit
		{"submit: автор draft→review", QATransitionInput{Action: QAActionSubmit, Status: "draft", Rel: relAuthor}, "review", ""},
		{"submit: координатор draft→review", QATransitionInput{Action: QAActionSubmit, Status: "draft", Rel: relCoord}, "review", ""},
		{"submit: посторонний", QATransitionInput{Action: QAActionSubmit, Status: "draft", Rel: relOther}, "", repository.QACodeForbidden},
		{"submit: ответственный не автор", QATransitionInput{Action: QAActionSubmit, Status: "draft", Rel: relResp}, "", repository.QACodeForbidden},
		{"submit: из review", QATransitionInput{Action: QAActionSubmit, Status: "review", Rel: relAuthor}, "", repository.QACodeInvalidState},
		// approve
		{"approve: координатор review→ready", QATransitionInput{Action: QAActionApprove, Status: "review", Rel: relCoord}, "ready", ""},
		{"approve: автор не может", QATransitionInput{Action: QAActionApprove, Status: "review", Rel: relAuthor}, "", repository.QACodeForbidden},
		{"approve: из draft", QATransitionInput{Action: QAActionApprove, Status: "draft", Rel: relCoord}, "", repository.QACodeInvalidState},
		{"approve: из ready", QATransitionInput{Action: QAActionApprove, Status: "ready", Rel: relCoord}, "", repository.QACodeInvalidState},
		// return
		{"return: review→draft", QATransitionInput{Action: QAActionReturn, Status: "review", Rel: relCoord, Reason: "уточнить"}, "draft", ""},
		{"return: ready→draft", QATransitionInput{Action: QAActionReturn, Status: "ready", Rel: relCoord, Reason: "уточнить"}, "draft", ""},
		{"return: без причины", QATransitionInput{Action: QAActionReturn, Status: "review", Rel: relCoord}, "", repository.QACodeValidation},
		{"return: автор не может", QATransitionInput{Action: QAActionReturn, Status: "review", Rel: relAuthor, Reason: "x"}, "", repository.QACodeForbidden},
		{"return: из sent", QATransitionInput{Action: QAActionReturn, Status: "sent", Rel: relCoord, Reason: "x"}, "", repository.QACodeInvalidState},
		{"return: версия в живом пакете", QATransitionInput{Action: QAActionReturn, Status: "ready", Rel: relCoord, Reason: "x", LiveInPackage: true}, "", repository.QACodeLockedInPackage},
		// withdraw
		{"withdraw: draft", QATransitionInput{Action: QAActionWithdraw, Status: "draft", Rel: relCoord, Reason: "дубль"}, "withdrawn", ""},
		{"withdraw: sent", QATransitionInput{Action: QAActionWithdraw, Status: "sent", Rel: relCoord, Reason: "дубль"}, "withdrawn", ""},
		{"withdraw: answered", QATransitionInput{Action: QAActionWithdraw, Status: "answered", Rel: relCoord, Reason: "дубль"}, "withdrawn", ""},
		{"withdraw: без причины", QATransitionInput{Action: QAActionWithdraw, Status: "draft", Rel: relCoord}, "", repository.QACodeValidation},
		{"withdraw: закрытый", QATransitionInput{Action: QAActionWithdraw, Status: "closed", Rel: relCoord, Reason: "x"}, "", repository.QACodeInvalidState},
		{"withdraw: уже снятый", QATransitionInput{Action: QAActionWithdraw, Status: "withdrawn", Rel: relCoord, Reason: "x"}, "", repository.QACodeInvalidState},
		{"withdraw: автор может", QATransitionInput{Action: QAActionWithdraw, Status: "draft", Rel: relAuthor, Reason: "x"}, "withdrawn", ""},
		{"withdraw: любой пользователь", QATransitionInput{Action: QAActionWithdraw, Status: "sent", Rel: QARelation{}, Reason: "x"}, "withdrawn", ""},
		{"withdraw: пакет сформирован", QATransitionInput{Action: QAActionWithdraw, Status: "ready", Rel: relCoord, Reason: "x", LiveInPackage: true, FormedInPackage: true}, "", repository.QACodeLockedInPackage},
		{"withdraw: пакет отправлен — можно", QATransitionInput{Action: QAActionWithdraw, Status: "sent", Rel: relCoord, Reason: "x", LiveInPackage: true}, "withdrawn", ""},
		// close
		{"close: автор из answered с решением", QATransitionInput{Action: QAActionClose, Status: "answered", Rel: relAuthor, HasDecision: decided}, "closed", ""},
		{"close: ответственный из partial", QATransitionInput{Action: QAActionClose, Status: "partial", Rel: relResp, HasDecision: decided}, "closed", ""},
		{"close: координатор из sent", QATransitionInput{Action: QAActionClose, Status: "sent", Rel: relCoord, HasDecision: decided}, "closed", ""},
		{"close: без решения", QATransitionInput{Action: QAActionClose, Status: "answered", Rel: relAuthor}, "", repository.QACodeCloseNeedsDecision},
		{"close: посторонний", QATransitionInput{Action: QAActionClose, Status: "answered", Rel: relOther, HasDecision: decided}, "", repository.QACodeForbidden},
		{"close: исходящий draft", QATransitionInput{Action: QAActionClose, Status: "draft", Direction: "outgoing", Rel: relCoord, HasDecision: decided}, "", repository.QACodeInvalidState},
		{"close: входящий draft", QATransitionInput{Action: QAActionClose, Status: "draft", Direction: "incoming", Rel: relCoord, HasDecision: decided}, "closed", ""},
		{"close: снятый", QATransitionInput{Action: QAActionClose, Status: "withdrawn", Rel: relCoord, HasDecision: decided}, "", repository.QACodeInvalidState},
		{"close: уже закрытый", QATransitionInput{Action: QAActionClose, Status: "closed", Rel: relCoord, HasDecision: decided}, "", repository.QACodeInvalidState},
		// reopen
		{"reopen: с ответами → answered", QATransitionInput{Action: QAActionReopen, Status: "closed", Rel: relCoord, HasAnswers: true}, "answered", ""},
		{"reopen: без ответов исходящий → sent", QATransitionInput{Action: QAActionReopen, Status: "closed", Direction: "outgoing", Rel: relCoord}, "sent", ""},
		{"reopen: без ответов входящий → review", QATransitionInput{Action: QAActionReopen, Status: "closed", Direction: "incoming", Rel: relCoord}, "review", ""},
		{"reopen: автор не может", QATransitionInput{Action: QAActionReopen, Status: "closed", Rel: relAuthor}, "", repository.QACodeForbidden},
		{"reopen: не закрытый", QATransitionInput{Action: QAActionReopen, Status: "answered", Rel: relCoord}, "", repository.QACodeInvalidState},
		// неизвестное действие
		{"неизвестное действие", QATransitionInput{Action: "explode", Status: "draft", Rel: relCoord}, "", repository.QACodeValidation},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := QATransition(c.in)
			if c.errKey != "" {
				if err == nil || err.Code != c.errKey {
					t.Fatalf("ожидалась ошибка %s, получено статус=%q err=%v", c.errKey, got, err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("ожидался статус %q, получено %q err=%v", c.want, got, err)
			}
		})
	}
}

func TestQATransitionAllStatusesNeverEscape(t *testing.T) {
	// Любое действие из любого статуса даёт либо допустимый статус, либо ошибку домена.
	statuses := []string{"draft", "review", "ready", "sent", "partial", "answered", "closed", "withdrawn"}
	actions := []QAAction{QAActionSubmit, QAActionApprove, QAActionReturn, QAActionWithdraw, QAActionClose, QAActionReopen}
	for _, st := range statuses {
		for _, a := range actions {
			for _, dir := range []string{"outgoing", "incoming"} {
				to, err := QATransition(QATransitionInput{Action: a, Status: st, Direction: dir, Rel: relCoord,
					Reason: "r", HasDecision: true, HasAnswers: true})
				if err == nil && !qaInStatuses(to, statuses...) {
					t.Fatalf("%s/%s/%s: недопустимый статус %q", st, a, dir, to)
				}
				// Из снятого выхода нет ни для одного действия.
				if st == "withdrawn" && err == nil {
					t.Fatalf("из withdrawn разрешено %s", a)
				}
			}
		}
	}
}

func TestQAEdit(t *testing.T) {
	type tc struct {
		name     string
		in       QAEditInput
		toReview bool
		errKey   string
	}
	ext := func(st string, rel QARelation, live bool) QAEditInput {
		return QAEditInput{Status: st, Rel: rel, TouchExternal: true, FormedInPackage: live}
	}
	cases := []tc{
		{"draft: автор", ext("draft", relAuthor, false), false, ""},
		{"review: координатор", ext("review", relCoord, false), false, ""},
		{"ready: координатор — статус сохраняется", ext("ready", relCoord, false), false, ""},
		{"ready: автор-не-координатор → review", ext("ready", relAuthor, false), true, ""},
		{"draft: посторонний", ext("draft", relOther, false), false, repository.QACodeForbidden},
		{"draft: только ответственный", ext("draft", relResp, false), false, repository.QACodeForbidden},
		{"ready в живом пакете", ext("ready", relCoord, true), false, repository.QACodeLockedInPackage},
		{"sent: автор правит, статус сохраняется", ext("sent", relAuthor, false), false, ""},
		{"sent: координатор", ext("sent", relCoord, false), false, ""},
		{"sent: посторонний", ext("sent", relOther, false), false, repository.QACodeForbidden},
		{"sent в сформированном пакете", ext("sent", relCoord, true), false, repository.QACodeLockedInPackage},
		{"partial: текст нельзя", ext("partial", relAuthor, false), false, repository.QACodeInvalidState},
		{"answered: текст нельзя", ext("answered", relAuthor, false), false, repository.QACodeInvalidState},
		{"closed: текст нельзя", ext("closed", relCoord, false), false, repository.QACodeInvalidState},
		{"withdrawn: ничего нельзя", ext("withdrawn", relCoord, false), false, repository.QACodeInvalidState},
		{"internal в sent — можно", QAEditInput{Status: "sent", Rel: relAuthor, TouchInternal: true}, false, ""},
		{"internal в closed — можно", QAEditInput{Status: "closed", Rel: relCoord, TouchInternal: true}, false, ""},
		{"internal в withdrawn — нельзя", QAEditInput{Status: "withdrawn", Rel: relCoord, TouchInternal: true}, false, repository.QACodeInvalidState},
		{"internal в живом пакете — можно", QAEditInput{Status: "ready", Rel: relAuthor, TouchInternal: true, FormedInPackage: true}, false, ""},
		{"internal: посторонний", QAEditInput{Status: "draft", Rel: relOther, TouchInternal: true}, false, repository.QACodeForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			toReview, err := QAEdit(c.in)
			if c.errKey != "" {
				if err == nil || err.Code != c.errKey {
					t.Fatalf("ожидалась ошибка %s, получено err=%v", c.errKey, err)
				}
				return
			}
			if err != nil || toReview != c.toReview {
				t.Fatalf("toReview=%v err=%v, ожидалось %v", toReview, err, c.toReview)
			}
		})
	}
}

func TestQAQuestionAttachmentUpload(t *testing.T) {
	for _, st := range []string{"draft", "review", "ready", "sent"} {
		if err := QAQuestionAttachmentUpload(st, relAuthor); err != nil {
			t.Errorf("%s: автор должен загружать: %v", st, err)
		}
		if err := QAQuestionAttachmentUpload(st, relOther); err == nil || err.Code != repository.QACodeForbidden {
			t.Errorf("%s: посторонний — ожидалось QA_FORBIDDEN, получено %v", st, err)
		}
	}
	for _, st := range []string{"partial", "answered", "closed", "withdrawn"} {
		if err := QAQuestionAttachmentUpload(st, relAuthor); err == nil || err.Code != repository.QACodeInvalidState {
			t.Errorf("%s: автор — ожидалось QA_INVALID_STATE, получено %v", st, err)
		}
	}
	for _, st := range []string{"draft", "sent", "answered", "closed"} {
		if err := QAQuestionAttachmentUpload(st, relCoord); err != nil {
			t.Errorf("%s: координатор должен загружать: %v", st, err)
		}
	}
	if err := QAQuestionAttachmentUpload("withdrawn", relCoord); err == nil || err.Code != repository.QACodeInvalidState {
		t.Errorf("withdrawn: координатор — ожидалось QA_INVALID_STATE, получено %v", err)
	}
}

func TestQANewVersionAndDecision(t *testing.T) {
	for _, st := range []string{"sent", "partial", "answered"} {
		if err := QANewVersion(st, relAuthor); err != nil {
			t.Errorf("%s: версия должна разрешаться: %v", st, err)
		}
	}
	for _, st := range []string{"draft", "review", "ready", "closed", "withdrawn"} {
		if err := QANewVersion(st, relCoord); err == nil || err.Code != repository.QACodeInvalidState {
			t.Errorf("%s: ожидалось QA_INVALID_STATE, получено %v", st, err)
		}
	}
	if err := QANewVersion("sent", relOther); err == nil || err.Code != repository.QACodeForbidden {
		t.Errorf("посторонний: ожидалось QA_FORBIDDEN, получено %v", err)
	}
	for _, st := range []string{"draft", "review", "ready", "sent", "partial", "answered", "closed"} {
		if err := QADecisionAllowed(st); err != nil {
			t.Errorf("решение в %s должно разрешаться: %v", st, err)
		}
	}
	if err := QADecisionAllowed("withdrawn"); err == nil {
		t.Error("решение у снятого вопроса должно отклоняться")
	}
}
