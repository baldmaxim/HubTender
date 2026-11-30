import { fetchQaQuestion } from '../../../../../lib/api/tenderQa';
import type { IQaQuestionCard } from '../../../../../lib/api/tenderQa.types';
import { useQaResource } from './useQaResource';

/** Карточка вопроса; null в id — не грузить. */
export const useTenderQaQuestion = (tenderNumber: string, questionId: string | null) =>
  useQaResource<IQaQuestionCard>(questionId ? `${tenderNumber}|${questionId}` : null, () =>
    fetchQaQuestion(tenderNumber, questionId ?? ''),
  );
