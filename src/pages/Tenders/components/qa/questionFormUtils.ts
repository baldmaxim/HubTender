import type { IQaQuestion, IQaQuestionFields } from '../../../../lib/api/tenderQa.types';

/** Значения формы: пустое поле — '' (на сервер уходит как null). */
export interface IQuestionFormValues {
  text: string;
  section: string;
  doc_cipher: string;
  doc_sheet: string;
  basis: string;
  doc_link: string;
  external_note: string;
  internal_note: string;
  responsible_id: string | null;
  parent_question_id: string | null;
  client_position_id: string | null;
}

export const EMPTY_QUESTION_VALUES: IQuestionFormValues = {
  text: '',
  section: '',
  doc_cipher: '',
  doc_sheet: '',
  basis: '',
  doc_link: '',
  external_note: '',
  internal_note: '',
  responsible_id: null,
  parent_question_id: null,
  client_position_id: null,
};

export const FIELD_LABELS: Record<keyof IQuestionFormValues, string> = {
  text: 'Вопрос',
  section: 'Раздел',
  doc_cipher: 'Шифр',
  doc_sheet: 'Лист',
  basis: 'Основание',
  doc_link: 'Ссылка',
  external_note: 'Пояснение для заказчика',
  internal_note: 'Внутренняя заметка',
  responsible_id: 'Ответственный',
  parent_question_id: 'Исходный вопрос',
  client_position_id: 'Позиция Заказчика',
};

/** Поля, которые принимает «Уточнить вопрос (новая версия)». */
export const VERSION_FIELDS: Array<keyof IQuestionFormValues> = [
  'text',
  'section',
  'doc_cipher',
  'doc_sheet',
  'basis',
  'external_note',
];

/** Внешние поля: правятся только до отправки, дальше — новой версией. */
export const EXTERNAL_FIELDS: Array<keyof IQuestionFormValues> = [
  'text',
  'section',
  'doc_cipher',
  'doc_sheet',
  'basis',
  'external_note',
];

const ALL_FIELDS = Object.keys(EMPTY_QUESTION_VALUES) as Array<keyof IQuestionFormValues>;

export const valuesFromQuestion = (q: IQaQuestion): IQuestionFormValues => ({
  text: q.text,
  section: q.section ?? '',
  doc_cipher: q.doc_cipher ?? '',
  doc_sheet: q.doc_sheet ?? '',
  basis: q.basis ?? '',
  doc_link: q.doc_link ?? '',
  external_note: q.external_note ?? '',
  internal_note: q.internal_note ?? '',
  responsible_id: q.responsible_id,
  parent_question_id: q.parent_question_id,
  client_position_id: q.client_position_id,
});

/** Значение поля в виде, пригодном для API: '' → null. */
const toApi = (v: string | null): string | null => {
  const s = (v ?? '').trim();
  return s === '' ? null : s;
};

/** Только изменённые относительно base поля (иначе сервер увидит правку внешних полей). */
export const diffValues = (
  values: IQuestionFormValues,
  base: IQuestionFormValues,
  fields: Array<keyof IQuestionFormValues> = ALL_FIELDS,
): Partial<IQaQuestionFields> => {
  const out: Record<string, string | null> = {};
  fields.forEach((key) => {
    if (toApi(values[key]) !== toApi(base[key])) out[key] = toApi(values[key]);
  });
  return out as Partial<IQaQuestionFields>;
};

/** Непустые поля для создания. */
export const filledValues = (
  values: IQuestionFormValues,
  fields: Array<keyof IQuestionFormValues> = ALL_FIELDS,
): Partial<IQaQuestionFields> => {
  const out: Record<string, string> = {};
  fields.forEach((key) => {
    const v = toApi(values[key]);
    if (v !== null) out[key] = v;
  });
  return out as Partial<IQaQuestionFields>;
};

/** Изменённые поля — подписанным текстом для блока «Ваш вариант». */
export const describeChanges = (
  values: IQuestionFormValues,
  base: IQuestionFormValues,
  users: Array<{ id: string; full_name: string }>,
): string => {
  const lines: string[] = [];
  ALL_FIELDS.forEach((key) => {
    if (key === 'parent_question_id' || key === 'client_position_id') return;
    const mine = (values[key] ?? '').trim();
    if (mine === (base[key] ?? '').trim()) return;
    const shown = key === 'responsible_id' ? (users.find((u) => u.id === mine)?.full_name ?? mine) : mine;
    lines.push(key === 'text' ? shown : `${FIELD_LABELS[key]}: ${shown || '—'}`);
  });
  return lines.join('\n\n');
};

/** Тело «новой версии»: поля версии целиком (не переданные сервер наследует от текущей). */
export const versionPayload = (values: IQuestionFormValues): Partial<IQaQuestionFields> => {
  const out: Record<string, string | null> = {};
  VERSION_FIELDS.forEach((key) => {
    out[key] = toApi(values[key]);
  });
  return out as Partial<IQaQuestionFields>;
};
