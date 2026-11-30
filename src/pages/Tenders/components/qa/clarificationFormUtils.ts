import type {
  IQaClarification,
  IQaClarificationFields,
  QaClarificationKind,
  QaExecStatus,
} from '../../../../lib/api/tenderQa.types';

export interface IClarificationValues {
  kind: QaClarificationKind;
  section: string;
  appendix: string;
  clause: string;
  original_text: string;
  proposed_text: string;
  rationale: string;
  required_text: string;
  document_ref: string;
  responsible_id: string | null;
  exec_status: QaExecStatus;
  note: string;
  pricing_note: string;
  legend: string;
}

export const EMPTY_CLARIFICATION_VALUES: IClarificationValues = {
  kind: 'tz_edit',
  section: '',
  appendix: '',
  clause: '',
  original_text: '',
  proposed_text: '',
  rationale: '',
  required_text: '',
  document_ref: '',
  responsible_id: null,
  exec_status: 'open',
  note: '',
  pricing_note: '',
  legend: '',
};

export interface IClarificationFieldDef {
  key: keyof IClarificationValues;
  label: string;
  /** true — многострочное поле; false — однострочное. */
  multiline: boolean;
}

/** Поля по виду уточнения (§1 и §8 docs/TENDER_QA.md). */
export const CLARIFICATION_FIELDS: Record<QaClarificationKind, IClarificationFieldDef[]> = {
  tz_edit: [
    { key: 'appendix', label: 'Наименование приложения, номер пункта', multiline: false },
    { key: 'clause', label: 'Пункт', multiline: false },
    { key: 'original_text', label: 'Наименование по ТЗ / требования', multiline: true },
    { key: 'proposed_text', label: 'Редакция СУ-10', multiline: true },
    { key: 'rationale', label: 'Обоснование', multiline: true },
    { key: 'pricing_note', label: 'Ценообразование', multiline: true },
    { key: 'legend', label: 'Условные обозначения', multiline: false },
  ],
  calc_check: [
    { key: 'required_text', label: 'Что учесть (наименование работ)', multiline: true },
    { key: 'document_ref', label: 'Документ-основание', multiline: false },
  ],
};

export const clarificationValuesFrom = (c: IQaClarification): IClarificationValues => ({
  kind: c.kind,
  section: c.section,
  appendix: c.appendix ?? '',
  clause: c.clause ?? '',
  original_text: c.original_text ?? '',
  proposed_text: c.proposed_text ?? '',
  rationale: c.rationale ?? '',
  required_text: c.required_text ?? '',
  document_ref: c.document_ref ?? '',
  responsible_id: c.responsible_id,
  exec_status: c.exec_status,
  note: c.note ?? '',
  pricing_note: c.pricing_note ?? '',
  legend: c.legend ?? '',
});

const toApi = (v: string | null): string | null => {
  const s = (v ?? '').trim();
  return s === '' ? null : s;
};

/** Только изменённые поля (kind не меняется). */
export const diffClarification = (
  values: IClarificationValues,
  base: IClarificationValues,
): Partial<IQaClarificationFields> => {
  const out: Record<string, string | null> = {};
  (Object.keys(values) as Array<keyof IClarificationValues>).forEach((key) => {
    if (key === 'kind') return;
    if (toApi(values[key]) !== toApi(base[key])) out[key] = toApi(values[key]);
  });
  return out as Partial<IQaClarificationFields>;
};

/** Непустые поля для создания (kind и section — обязательные). */
export const filledClarification = (
  values: IClarificationValues,
): Partial<IQaClarificationFields> & Pick<IQaClarificationFields, 'kind' | 'section'> => {
  const out: Record<string, string> = {};
  // Только поля выбранного вида и общие: скрытые поля другого вида на сервер не уходят.
  const keys: Array<keyof IClarificationValues> = [
    'responsible_id',
    'exec_status',
    'note',
    ...CLARIFICATION_FIELDS[values.kind].map((d) => d.key),
  ];
  keys.forEach((key) => {
    const v = toApi(values[key]);
    if (v !== null) out[key] = v;
  });
  return { ...out, kind: values.kind, section: values.section.trim() } as Partial<IQaClarificationFields> &
    Pick<IQaClarificationFields, 'kind' | 'section'>;
};

/** Изменённые текстовые поля подписанным текстом («Ваш вариант» при конфликте). */
export const describeClarificationChanges = (
  values: IClarificationValues,
  base: IClarificationValues,
): string => {
  const defs: IClarificationFieldDef[] = [
    { key: 'section', label: 'Раздел', multiline: false },
    ...CLARIFICATION_FIELDS[values.kind],
    { key: 'note', label: 'Комментарий', multiline: true },
  ];
  return defs
    .filter((d) => toApi(values[d.key]) !== toApi(base[d.key]))
    .map((d) => `${d.label}: ${values[d.key] ?? ''}`)
    .join('\n\n');
};
