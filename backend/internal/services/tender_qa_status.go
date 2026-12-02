package services

import "github.com/su10/hubtender/backend/internal/repository"

// Статусная машина вопроса (§2 docs/TENDER_QA.md) — чистые функции без БД.

// QAAction — действие над статусом вопроса.
type QAAction string

const (
	QAActionSubmit   QAAction = "submit"
	QAActionApprove  QAAction = "approve"
	QAActionReturn   QAAction = "return"
	QAActionWithdraw QAAction = "withdraw"
	QAActionClose    QAAction = "close"
	QAActionReopen   QAAction = "reopen"
)

// QARelation — отношение вызывающего к вопросу.
type QARelation struct {
	IsCoordinator bool
	IsAuthor      bool
	IsResponsible bool
}

// QATransitionInput — всё, что нужно для решения о переходе.
type QATransitionInput struct {
	Action          QAAction
	Status          string
	Direction       string
	Rel             QARelation
	Reason          string
	LiveInPackage   bool // текущая версия в живом (не отменённом) пакете
	FormedInPackage bool // текущая версия в пакете «сформирован»
	HasAnswers      bool
	HasDecision     bool // decision_text непустой ИЛИ acknowledged
}

func qaStateErr(msg string) *repository.QAError {
	return repository.NewQAError(repository.QACodeInvalidState, msg)
}

func qaInStatuses(status string, list ...string) bool {
	for _, s := range list {
		if s == status {
			return true
		}
	}
	return false
}

// QATransition возвращает новый статус или ошибку домена.
// Порядок проверок: право → состояние → обязательные данные.
func QATransition(in QATransitionInput) (string, *repository.QAError) {
	switch in.Action {
	case QAActionSubmit:
		if !in.Rel.IsAuthor && !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Отправить на проверку может автор или координатор")
		}
		if in.Status != repository.QAStatusDraft {
			return "", qaStateErr("На проверку можно отправить только черновик")
		}
		return repository.QAStatusReview, nil

	case QAActionApprove:
		if !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Утверждать вопросы может только координатор")
		}
		if in.Status != repository.QAStatusReview {
			return "", qaStateErr("Утвердить можно только вопрос на проверке")
		}
		return repository.QAStatusReady, nil

	case QAActionReturn:
		if !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Возвращать вопросы может только координатор")
		}
		if in.Reason == "" {
			return "", repository.NewQAError(repository.QACodeValidation, "Укажите причину возврата")
		}
		if !qaInStatuses(in.Status, repository.QAStatusReview, repository.QAStatusReady) {
			return "", qaStateErr("Вернуть в черновик можно вопрос на проверке или готовый к отправке")
		}
		if in.LiveInPackage {
			return "", repository.NewQAError(repository.QACodeLockedInPackage, "Вопрос входит в пакет — сначала отмените пакет")
		}
		return repository.QAStatusDraft, nil

	case QAActionWithdraw:
		if !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Снимать вопросы может только координатор")
		}
		if in.Reason == "" {
			return "", repository.NewQAError(repository.QACodeValidation, "Укажите причину снятия")
		}
		if qaInStatuses(in.Status, repository.QAStatusClosed, repository.QAStatusWithdrawn) {
			return "", qaStateErr("Закрытый или уже снятый вопрос снять нельзя")
		}
		if in.FormedInPackage {
			return "", repository.NewQAError(repository.QACodeLockedInPackage, "Вопрос входит в сформированный пакет — сначала отмените пакет")
		}
		return repository.QAStatusWithdrawn, nil

	case QAActionClose:
		if !in.Rel.IsAuthor && !in.Rel.IsResponsible && !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Закрыть вопрос может автор, ответственный или координатор")
		}
		closable := []string{repository.QAStatusSent, repository.QAStatusPartial, repository.QAStatusAnswered}
		if in.Direction == repository.QADirectionIncoming {
			// Вопросы заказчика никогда не отправляются — закрываются из любого рабочего статуса.
			closable = append(closable, repository.QAStatusDraft, repository.QAStatusReview, repository.QAStatusReady)
		}
		if !qaInStatuses(in.Status, closable...) {
			return "", qaStateErr("Закрыть можно отправленный вопрос или вопрос с ответом")
		}
		if !in.HasDecision {
			return "", repository.NewQAError(repository.QACodeCloseNeedsDecision,
				"Для закрытия укажите принятое решение или отметьте «Принято к сведению»")
		}
		return repository.QAStatusClosed, nil

	case QAActionReopen:
		if !in.Rel.IsCoordinator {
			return "", QAForbiddenError("Переоткрывать вопросы может только координатор")
		}
		if in.Status != repository.QAStatusClosed {
			return "", qaStateErr("Переоткрыть можно только закрытый вопрос")
		}
		switch {
		case in.HasAnswers:
			return repository.QAStatusAnswered, nil
		case in.Direction == repository.QADirectionIncoming:
			return repository.QAStatusReview, nil
		default:
			return repository.QAStatusSent, nil
		}
	}
	return "", repository.NewQAError(repository.QACodeValidation, "Неизвестное действие")
}

// QAEditInput — решение о правке полей вопроса.
type QAEditInput struct {
	Status        string
	Rel           QARelation
	TouchExternal bool // текст, раздел, шифр, лист, основание, пояснение для заказчика
	TouchInternal bool // ответственный, внутренняя заметка, ссылка, позиция, родитель
	// FormedInPackage — текущая версия в пакете «формируется»; отправленный пакет правку не блокирует.
	FormedInPackage bool
}

// QAEdit решает, можно ли править; returnToReview — автор-не-координатор правит
// готовый вопрос, и тот возвращается на проверку.
func QAEdit(in QAEditInput) (returnToReview bool, err *repository.QAError) {
	if !in.Rel.IsAuthor && !in.Rel.IsCoordinator {
		return false, QAForbiddenError("Править вопрос может автор или координатор")
	}
	if in.Status == repository.QAStatusWithdrawn {
		return false, qaStateErr("Снятый вопрос не редактируется")
	}
	if !in.TouchExternal {
		return false, nil
	}
	if !repository.IsQAEditableStatus(in.Status) {
		if in.Status == repository.QAStatusClosed {
			return false, qaStateErr("Закрытый вопрос не редактируется")
		}
		return false, qaStateErr("Вопрос с ответом меняется только новой версией")
	}
	if in.FormedInPackage {
		return false, repository.NewQAError(repository.QACodeLockedInPackage, "Вопрос входит в пакет — сначала отмените пакет")
	}
	return in.Status == repository.QAStatusReady && !in.Rel.IsCoordinator, nil
}

// QANewVersion решает, можно ли создать новую версию отправленного вопроса.
func QANewVersion(status string, rel QARelation) *repository.QAError {
	if !rel.IsAuthor && !rel.IsCoordinator {
		return QAForbiddenError("Создать новую версию может автор или координатор")
	}
	if !qaInStatuses(status, repository.QAStatusSent, repository.QAStatusPartial, repository.QAStatusAnswered) {
		return qaStateErr("Новая версия создаётся только после отправки вопроса")
	}
	return nil
}

// QADecisionAllowed — решение, «принято к сведению» и «учтено» меняет любой участник, кроме снятых.
func QADecisionAllowed(status string) *repository.QAError {
	if status == repository.QAStatusWithdrawn {
		return qaStateErr("Снятый вопрос не редактируется")
	}
	return nil
}
