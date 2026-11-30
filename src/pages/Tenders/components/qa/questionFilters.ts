import type { IQaQuestionItem, QaQuestionStatus } from '../../../../lib/api/tenderQa.types';

export interface IQuestionFilters {
  query: string;
  statuses: QaQuestionStatus[];
  section: string | null;
  responsibleId: string | null;
  packageId: string | null;
  kind: QuestionKindFilter;
}

/** Вид вопроса: все / наши (outgoing) / доп. вопросы (incoming). */
export type QuestionKindFilter = 'all' | 'ours' | 'extra';

export const EMPTY_QUESTION_FILTERS: IQuestionFilters = {
  query: '',
  statuses: [],
  section: null,
  responsibleId: null,
  packageId: null,
  kind: 'all',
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
  ]
    .filter(Boolean)
    .join('\n')
    .toLowerCase();

export const filterQuestions = (items: IQaQuestionItem[], f: IQuestionFilters): IQaQuestionItem[] => {
  const needle = f.query.trim().toLowerCase();
  return items.filter((q) => {
    if (f.statuses.length && !f.statuses.includes(q.status)) return false;
    if (f.section !== null && (q.section ?? '') !== f.section) return false;
    if (f.responsibleId !== null && q.responsible_id !== f.responsibleId) return false;
    if (f.kind === 'ours' && q.direction === 'incoming') return false;
    if (f.kind === 'extra' && q.direction !== 'incoming') return false;
    if (f.packageId !== null && !q.packages.some((p) => p.id === f.packageId)) return false;
    return !needle || haystack(q).includes(needle);
  });
};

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
