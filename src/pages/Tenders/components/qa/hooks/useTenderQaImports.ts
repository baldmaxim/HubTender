import { fetchQaImports } from '../../../../../lib/api/tenderQaImports';
import type { IQaSource } from '../../../../../lib/api/tenderQaPackages.types';
import { useQaRefreshing } from './useQaRefreshing';
import { useQaResource } from './useQaResource';

/** История источников ответов; перечитывается при изменении refreshKey. */
export const useTenderQaImports = (tenderNumber: string | null, refreshKey: number) => {
  const resource = useQaResource<IQaSource[]>(tenderNumber, () => fetchQaImports(tenderNumber ?? ''));
  useQaRefreshing(refreshKey, resource.reload);
  return resource;
};
