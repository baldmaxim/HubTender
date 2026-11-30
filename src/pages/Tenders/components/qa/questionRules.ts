import type { IQaMe, IQaQuestion, QaQuestionAction } from '../../../../lib/api/tenderQa.types';

// Видимость действий — зеркало правил сервера (backend/internal/services/tender_qa_status.go);
// окончательное решение всегда за сервером (409/403/422 показываем пользователю).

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

const EDITABLE_EXTERNAL = ['draft', 'review', 'ready'];
const SENT_STATES = ['sent', 'partial', 'answered'];

export const getQuestionPermissions = (q: IQaQuestion, me: IQaMe): IQuestionPermissions => {
  const coord = me.is_coordinator;
  const isAuthor = q.author_id !== null && q.author_id === me.user_id;
  const isResponsible = q.responsible_id !== null && q.responsible_id === me.user_id;
  const status = q.status;
  const actions: QaQuestionAction[] = [];

  if ((isAuthor || coord) && status === 'draft') actions.push('submit');
  if (coord && status === 'review') actions.push('approve');
  if (coord && (status === 'review' || status === 'ready')) actions.push('return');
  const closable =
    SENT_STATES.includes(status) ||
    (q.direction === 'incoming' && EDITABLE_EXTERNAL.includes(status));
  if ((isAuthor || isResponsible || coord) && closable) actions.push('close');
  if (coord && status === 'closed') actions.push('reopen');
  if (coord && status !== 'closed' && status !== 'withdrawn') actions.push('withdraw');

  return {
    isAuthor,
    isResponsible,
    actions,
    canEdit: (isAuthor || coord) && status !== 'withdrawn',
    canEditExternal: (isAuthor || coord) && EDITABLE_EXTERNAL.includes(status),
    canNewVersion: (isAuthor || coord) && SENT_STATES.includes(status),
    canDecide: status !== 'withdrawn',
    canDeleteAttachment: (createdBy) => coord || (createdBy !== null && createdBy === me.user_id),
  };
};
