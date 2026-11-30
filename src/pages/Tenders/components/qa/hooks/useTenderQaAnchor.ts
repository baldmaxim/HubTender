import { useMemo } from 'react';
import { fetchQaAnchor, fetchQaMe } from '../../../../../lib/api/tenderQa';
import type { IQaAnchor, IQaErrorInfo, IQaMe } from '../../../../../lib/api/tenderQa.types';
import { useQaResource } from './useQaResource';

export interface ITenderQaAccess {
  anchor: IQaAnchor | null;
  me: IQaMe | null;
  loading: boolean;
  error: IQaErrorInfo | null;
}

/** Якорь по id строки перечня (номер тендера) и права текущего пользователя. */
export const useTenderQaAnchor = (registryId: string | null): ITenderQaAccess => {
  const anchorRes = useQaResource<IQaAnchor>(registryId, () => fetchQaAnchor(registryId ?? ''));
  const number = anchorRes.data?.tender_number ?? null;
  const meRes = useQaResource<IQaMe>(number, () => fetchQaMe(number ?? ''));

  return useMemo(
    () => ({
      anchor: anchorRes.data,
      me: meRes.data,
      loading: anchorRes.loading || (number !== null && meRes.loading),
      error: anchorRes.error ?? meRes.error,
    }),
    [anchorRes.data, anchorRes.loading, anchorRes.error, meRes.data, meRes.loading, meRes.error, number],
  );
};
