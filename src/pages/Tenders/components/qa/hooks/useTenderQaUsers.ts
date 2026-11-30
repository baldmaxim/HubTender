import { fetchQaUsers } from '../../../../../lib/api/tenderQa';
import type { IQaUser } from '../../../../../lib/api/tenderQa.types';
import { useQaResource } from './useQaResource';

/** Пользователи для выбора ответственного. */
export const useTenderQaUsers = (tenderNumber: string | null) =>
  useQaResource<IQaUser[]>(tenderNumber, () => fetchQaUsers(tenderNumber ?? ''));
