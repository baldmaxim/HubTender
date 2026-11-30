import type { DefaultOptionType } from 'antd/es/select';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import type {
  IQaImportCandidate,
  IQaImportColumns,
  IQaImportRow,
  IQaPackage,
  QaImportColumnKey,
  QaMatchResult,
  QaRowDecision,
} from '../../../../lib/api/tenderQaPackages.types';
import { questionLabel, truncate } from './qaFormat';
import type { IStatusMeta } from './statusMeta';

export const IMPORT_RESULT_META: Record<QaMatchResult, IStatusMeta> = {
  exact: { label: 'Точное совпадение', color: 'success' },
  review: { label: 'Нужна проверка', color: 'warning' },
  duplicate: { label: 'Повтор', color: 'default' },
  error: { label: 'Ошибка', color: 'error' },
  empty: { label: 'Пустой ответ', color: 'default' },
};

export const IMPORT_RESULT_ORDER: QaMatchResult[] = ['exact', 'review', 'duplicate', 'error', 'empty'];

export const IMPORT_DECISION_META: Record<Exclude<QaRowDecision, 'pending'>, IStatusMeta> = {
  deferred: { label: 'Отложена', color: 'gold' },
  skipped: { label: 'Пропущена', color: 'default' },
  confirmed: { label: 'Подтверждена', color: 'green' },
};

export const IMPORT_COLUMN_LABELS: Record<QaImportColumnKey, string> = {
  form_no: '№ на форме',
  external_id: 'ID строки',
  question: 'Вопрос',
  ref: 'Раздел, шифр, лист',
  answer: 'Ответ заказчика',
};

export const IMPORT_COLUMN_KEYS: QaImportColumnKey[] = ['form_no', 'external_id', 'question', 'ref', 'answer'];

export const EMPTY_IMPORT_COLUMNS: IQaImportColumns = {
  form_no: -1,
  external_id: -1,
  question: -1,
  ref: -1,
  answer: -1,
};

/** Буква колонки Excel по индексу с нуля: 0 → A, 26 → AA. */
export const columnLetter = (index: number): string => {
  let n = index;
  let out = '';
  do {
    out = String.fromCharCode(65 + (n % 26)) + out;
    n = Math.floor(n / 26) - 1;
  } while (n >= 0);
  return out;
};

/** Пакеты для выбора: отменённые не предлагаем. */
export const packageOptions = (packages: IQaPackage[]): { value: string; label: string }[] =>
  packages
    .filter((p) => p.status !== 'cancelled')
    .map((p) => ({ value: p.id, label: `Пакет № ${p.number} (${p.public_id})` }));

const candidateLabel = (c: IQaImportCandidate): string =>
  `${questionLabel(c.seq, c.text)} · ${Math.round(c.score * 100)}% · ${c.reason}`;

/** Варианты привязки: сначала кандидаты с оценкой и причиной, затем остальные исходящие вопросы. */
export const buildQuestionOptions = (row: IQaImportRow, questions: IQaQuestionItem[]): DefaultOptionType[] => {
  const known = new Set(questions.map((q) => q.id));
  const candidateIds = new Set(row.candidates.map((c) => c.question_id));
  const result: DefaultOptionType[] = [];
  if (row.candidates.length > 0) {
    result.push({
      label: 'Предложенные',
      options: row.candidates.map((c) => ({ value: c.question_id, label: candidateLabel(c) })),
    });
  }
  const rest = questions
    .filter((q) => !candidateIds.has(q.id))
    .map((q) => ({ value: q.id, label: questionLabel(q.seq, q.text) }));
  if (rest.length > 0) result.push({ label: 'Все вопросы тендера', options: rest });
  // Привязанный вопрос, которого нет среди вариантов (например, неактуальный) — чтобы значение не показывалось сырым UUID.
  const orphans = row.proposed_question_ids.filter((id) => !known.has(id) && !candidateIds.has(id));
  if (orphans.length > 0) {
    result.push({ label: 'Прочие', options: orphans.map((id) => ({ value: id, label: `Вопрос ${truncate(id, 8)}` })) });
  }
  return result;
};
