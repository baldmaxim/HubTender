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
export const useTenderQaAnchor = (
  registryId: string | null,
  directAnchor: IQaAnchor | null = null,
): ITenderQaAccess => {
  // directAnchor (открытие по номеру тендера) — якорь с сервера не запрашиваем.
  const anchorRes = useQaResource<IQaAnchor>(directAnchor ? null : registryId, () =>
    fetchQaAnchor(registryId ?? ''),
  );
  const anchor = directAnchor ?? anchorRes.data;
  const number = anchor?.tender_number ?? null;
  const meRes = useQaResource<IQaMe>(number, () => fetchQaMe(number ?? ''));

  return useMemo(
    () => ({
      anchor,
      me: meRes.data,
      loading: anchorRes.loading || (number !== null && meRes.loading),
      error: anchorRes.error ?? meRes.error,
    }),
    [anchor, anchorRes.loading, anchorRes.error, meRes.data, meRes.loading, meRes.error, number],
  );
};
