import { fetchQaPackages } from '../../../../../lib/api/tenderQaPackages';
import type { IQaPackage } from '../../../../../lib/api/tenderQaPackages.types';
import { useQaRefreshing } from './useQaRefreshing';
import { useQaResource } from './useQaResource';

/** Пакеты тендера; перечитываются при изменении refreshKey (мастер, импорт). */
export const useTenderQaPackages = (tenderNumber: string | null, refreshKey: number) => {
  const resource = useQaResource<IQaPackage[]>(tenderNumber, () => fetchQaPackages(tenderNumber ?? ''));
  useQaRefreshing(refreshKey, resource.reload);
  return resource;
};
