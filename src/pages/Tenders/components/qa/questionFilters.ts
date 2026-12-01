import type { IQaQuestionItem, QaQuestionStatus } from '../../../../lib/api/tenderQa.types';

/** Чипы над таблицей: все / без ответа / с ответом. */
export type QuestionChip = 'all' | 'noAnswer' | 'answered';

export const CHIP_STATUSES: Record<Exclude<QuestionChip, 'all'>, QaQuestionStatus[]> = {
  noAnswer: ['draft', 'review', 'ready', 'sent', 'partial'],
  answered: ['answered', 'closed'],
};

export const CHIP_LABEL: Record<QuestionChip, string> = {
  all: 'Все',
  noAnswer: 'Без ответа',
  answered: 'С ответом',
};

export const CHIP_ORDER: QuestionChip[] = ['all', 'noAnswer', 'answered'];

export interface IQuestionFilters {
  query: string;
  chip: QuestionChip;
  section: string | null;
  responsibleId: string | null;
  packageId: string | null;
  kind: QuestionKindFilter;
  /** Снятые вопросы скрыты по умолчанию. */
  showWithdrawn: boolean;
}

/** Вид вопроса: все / наши (outgoing) / доп. вопросы (incoming). */
export type QuestionKindFilter = 'all' | 'ours' | 'extra';

export const EMPTY_QUESTION_FILTERS: IQuestionFilters = {
  query: '',
  chip: 'all',
  section: null,
  responsibleId: null,
  packageId: null,
  kind: 'all',
  showWithdrawn: false,
};

const haystack = (q: IQaQuestionItem): string =>
  [
    `в-${q.seq}`,
    String(q.seq),
    q.legacy_number,
    q.text,
    q.section,
    q.doc_cipher,
    q.doc_sheet,
    q.basis,
    q.responsible_name,
    q.last_answer?.text,
    q.decision_text,
  ]
    .filter(Boolean)
    .join('\n')
    .toLowerCase();

const matchesChip = (q: IQaQuestionItem, chip: QuestionChip): boolean =>
  chip === 'all' || CHIP_STATUSES[chip].includes(q.status);

const matchesRest = (q: IQaQuestionItem, f: IQuestionFilters, needle: string): boolean => {
  if (q.status === 'withdrawn' && !f.showWithdrawn) return false;
  if (f.section !== null && (q.section ?? '') !== f.section) return false;
  if (f.responsibleId !== null && q.responsible_id !== f.responsibleId) return false;
  if (f.kind === 'ours' && q.direction === 'incoming') return false;
  if (f.kind === 'extra' && q.direction !== 'incoming') return false;
  if (f.packageId !== null && !q.packages.some((p) => p.id === f.packageId)) return false;
  return !needle || haystack(q).includes(needle);
};

export const filterQuestions = (items: IQaQuestionItem[], f: IQuestionFilters): IQaQuestionItem[] => {
  const needle = f.query.trim().toLowerCase();
  return items.filter((q) => matchesChip(q, f.chip) && matchesRest(q, f, needle));
};

/** Счётчики чипов — по остальным фильтрам (без самого чипа). */
export const countChips = (items: IQaQuestionItem[], f: IQuestionFilters): Record<QuestionChip, number> => {
  const needle = f.query.trim().toLowerCase();
  const rest = items.filter((q) => matchesRest(q, f, needle));
  const count = (chip: QuestionChip) => rest.filter((q) => matchesChip(q, chip)).length;
  return { all: count('all'), noAnswer: count('noAnswer'), answered: count('answered') };
};

/** Число активных фильтров окна «Фильтры»: раздел, ответственный, пакет, вид. */
export const countExtraFilters = (f: IQuestionFilters): number =>
  [f.section !== null, f.responsibleId !== null, f.packageId !== null, f.kind !== 'all'].filter(Boolean).length;

/** Включены ли фильтры окна «Фильтры» (раздел, ответственный, пакет, вид, снятые). */
export const hasExtraFilters = (f: IQuestionFilters): boolean =>
  f.section !== null ||
  f.responsibleId !== null ||
  f.packageId !== null ||
  f.kind !== 'all' ||
  f.showWithdrawn;

export interface IFilterOption {
  value: string;
  label: string;
}

/** Опции фильтров собираются из полного (нефильтрованного) списка вопросов. */
export const buildFilterOptions = (
  items: IQaQuestionItem[],
): { sections: IFilterOption[]; responsibles: IFilterOption[]; packages: IFilterOption[] } => {
  const sections = new Set<string>();
  const responsibles = new Map<string, string>();
  const packages = new Map<string, number>();
  items.forEach((q) => {
    const s = (q.section ?? '').trim();
    if (s) sections.add(s);
    if (q.responsible_id) responsibles.set(q.responsible_id, q.responsible_name ?? q.responsible_id);
    q.packages.forEach((p) => packages.set(p.id, p.number));
  });
  return {
    sections: Array.from(sections)
      .sort((a, b) => a.localeCompare(b, 'ru'))
      .map((value) => ({ value, label: value })),
    responsibles: Array.from(responsibles.entries())
      .sort((a, b) => a[1].localeCompare(b[1], 'ru'))
      .map(([value, label]) => ({ value, label })),
    packages: Array.from(packages.entries())
      .sort((a, b) => a[1] - b[1])
      .map(([value, number]) => ({ value, label: `Пакет № ${number}` })),
  };
};
