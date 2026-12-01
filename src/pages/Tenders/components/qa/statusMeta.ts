import type {
  QaClarificationKind,
  QaExecStatus,
  QaQuestionAction,
  QaQuestionStatus,
} from '../../../../lib/api/tenderQa.types';

export interface IStatusMeta {
  label: string;
  /** Preset-цвет antd Tag (подстраивается под тёмную/светлую тему). */
  color: string;
}

export const QUESTION_STATUS_META: Record<QaQuestionStatus, IStatusMeta> = {
  draft: { label: 'Черновик', color: 'default' },
  review: { label: 'На проверке', color: 'gold' },
  ready: { label: 'Готов к отправке', color: 'cyan' },
  sent: { label: 'Отправлен', color: 'blue' },
  partial: { label: 'Частичный ответ', color: 'orange' },
  answered: { label: 'Ответ получен', color: 'green' },
  closed: { label: 'Закрыт', color: 'geekblue' },
  withdrawn: { label: 'Снят', color: 'volcano' },
};

/** Статус для пользователя: 8 внутренних статусов сведены к 4 + «Снят». Точные статусы — в «Подробнее» и журнале. */
export interface IUserStatusMeta extends IStatusMeta {
  tooltip?: string;
}

export const USER_STATUS_META: Record<QaQuestionStatus, IUserStatusMeta> = {
  draft: { label: 'К отправке', color: 'default' },
  review: { label: 'К отправке', color: 'default' },
  ready: { label: 'К отправке', color: 'default' },
  sent: { label: 'Ждём ответ', color: 'blue' },
  partial: { label: 'Ждём ответ', color: 'blue', tooltip: 'Частичный ответ' },
  answered: { label: 'Ответ получен', color: 'green' },
  closed: { label: 'Решено', color: 'geekblue' },
  withdrawn: { label: 'Снят', color: 'volcano' },
};

export const QUESTION_STATUS_ORDER: QaQuestionStatus[] = [
  'draft',
  'review',
  'ready',
  'sent',
  'partial',
  'answered',
  'closed',
  'withdrawn',
];

export const EXEC_STATUS_META: Record<QaExecStatus, IStatusMeta> = {
  open: { label: 'Открыто', color: 'gold' },
  in_progress: { label: 'В работе', color: 'blue' },
  done: { label: 'Выполнено', color: 'green' },
  not_needed: { label: 'Не требуется', color: 'default' },
};

export const CLARIFICATION_KIND_META: Record<QaClarificationKind, IStatusMeta> = {
  tz_edit: { label: 'Правка ТЗ', color: 'purple' },
  calc_check: { label: 'Проверка расчёта', color: 'cyan' },
};

export const PACKAGE_STATUS_META: Record<string, IStatusMeta> = {
  formed: { label: 'Сформирован', color: 'gold' },
  sent: { label: 'Отправлен', color: 'blue' },
  cancelled: { label: 'Отменён', color: 'default' },
};

export const ANSWER_KIND_LABEL: Record<string, string> = {
  full: 'Полный ответ',
  partial: 'Частичный ответ',
};

export const SOURCE_KIND_LABEL: Record<string, string> = {
  xlsx: 'Файл Excel',
  email: 'Письмо',
  legacy_qa: 'Перенос из таблицы',
  legacy_tz: 'Перенос из таблицы',
};

export const ACTION_LABEL: Record<QaQuestionAction, string> = {
  submit: 'На проверку',
  approve: 'Утвердить',
  return: 'Вернуть в черновик',
  withdraw: 'Снять вопрос',
  close: 'Решено ✓',
  reopen: 'Открыть снова',
};

/** Подписи действий в меню «…» строки вопроса. */
export const ACTION_MENU_LABEL: Record<QaQuestionAction, string> = {
  ...ACTION_LABEL,
  close: 'Закрыть вопрос',
};

export const CLOSE_HINT = 'Впишите решение или нажмите «Принято к сведению»';

export const AUDIT_ACTION_LABEL: Record<string, string> = {
  'question.create': 'Создан вопрос',
  'question.update': 'Изменены поля',
  'question.submit': 'Отправлен на проверку',
  'question.approve': 'Утверждён',
  'question.return': 'Возвращён в черновик',
  'question.withdraw': 'Снят',
  'question.close': 'Закрыт',
  'question.reopen': 'Переоткрыт',
  'question.version': 'Новая версия',
  'question.decision': 'Изменено решение СУ-10',
  'question.accounted': 'Изменена отметка «Учтено»',
  'attachment.upload': 'Загружено вложение',
  'attachment.delete': 'Удалено вложение',
  'clarification.link': 'Изменены связи уточнения',
  'legacy.apply': 'Перенос из таблицы',
};

/** Подсказки раздела; к ним добавляются уже встречающиеся в вопросах. */
export const SECTION_SUGGESTIONS: string[] = [
  'Общестрой',
  'Фасад, остекление',
  'Отделка',
  'ЭОМ, СС',
  'ОВ, ВК',
];

export const QA_NO_ACCESS_TEXT = 'Нет доступа';
