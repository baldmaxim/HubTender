import { fetchQaQuestions } from '../../../../../lib/api/tenderQa';
import type { IQaQuestionItem } from '../../../../../lib/api/tenderQa.types';
import { useQaResource } from './useQaResource';

/** Все вопросы тендера (фильтрация на клиенте — списки небольшие, опции фильтров берутся из полного набора). */
export const useTenderQaQuestions = (tenderNumber: string | null) =>
  useQaResource<IQaQuestionItem[]>(tenderNumber, () => fetchQaQuestions(tenderNumber ?? ''));
