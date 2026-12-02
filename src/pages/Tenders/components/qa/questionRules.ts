import type { IQaMe, IQaQuestion, QaQuestionAction } from '../../../../lib/api/tenderQa.types';

// Видимость действий — зеркало правил сервера (backend/internal/services/tender_qa_status.go);
// окончательное решение всегда за сервером (409/403/422 показываем пользователю).
// Одобрение (submit/approve/return) в интерфейсе не используется — вопросы в нём не нуждаются.

export interface IQuestionPermissions {
  isAuthor: boolean;
  isResponsible: boolean;
  actions: QaQuestionAction[];
  canEdit: boolean;
  /** Внешние поля (текст, раздел, шифр, лист, основание, пояснение) правятся прямо. */
  canEditExternal: boolean;
  canNewVersion: boolean;
  canDecide: boolean;
  canDeleteAttachment: (createdBy: string | null) => boolean;
}

/** Вопрос без ответа: внешние поля и вложения правятся прямо, в том числе после отправки заказчику. */
const EDITABLE_STATUSES = ['draft', 'review', 'ready', 'sent'];
/** Входящий вопрос закрывается и до отправки: для него «без отправки» — эти статусы. */
const UNSENT_STATUSES = ['draft', 'review', 'ready'];
const SENT_STATES = ['sent', 'partial', 'answered'];

export const getQuestionPermissions = (q: IQaQuestion, me: IQaMe): IQuestionPermissions => {
  const coord = me.is_coordinator;
  const isAuthor = q.author_id !== null && q.author_id === me.user_id;
  const isResponsible = q.responsible_id !== null && q.responsible_id === me.user_id;
  const status = q.status;
  const actions: QaQuestionAction[] = [];

  const closable =
    SENT_STATES.includes(status) ||
    (q.direction === 'incoming' && UNSENT_STATUSES.includes(status));
  if ((isAuthor || isResponsible || coord) && closable) actions.push('close');
  if (coord && status === 'closed') actions.push('reopen');
  if (coord && status !== 'closed' && status !== 'withdrawn') actions.push('withdraw');

  return {
    isAuthor,
    isResponsible,
    actions,
    canEdit: (isAuthor || coord) && status !== 'withdrawn',
    canEditExternal: (isAuthor || coord) && EDITABLE_STATUSES.includes(status),
    canNewVersion: (isAuthor || coord) && SENT_STATES.includes(status),
    canDecide: status !== 'withdrawn',
    canDeleteAttachment: (createdBy) => coord || (createdBy !== null && createdBy === me.user_id),
  };
};
