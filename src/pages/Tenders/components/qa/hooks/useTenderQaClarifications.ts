import { fetchQaClarifications } from '../../../../../lib/api/tenderQa';
import type { IQaClarification } from '../../../../../lib/api/tenderQa.types';
import { useQaResource } from './useQaResource';

/** Все уточнения тендера (фильтры вида/статуса — на клиенте). */
export const useTenderQaClarifications = (tenderNumber: string | null) =>
  useQaResource<IQaClarification[]>(tenderNumber, () => fetchQaClarifications(tenderNumber ?? ''));
