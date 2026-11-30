import { useCallback, useEffect, useRef, useState } from 'react';
import { getQaErrorInfo } from '../../../../../lib/api/tenderQa';
import type { IQaErrorInfo } from '../../../../../lib/api/tenderQa.types';

export interface IQaResource<T> {
  data: T | null;
  loading: boolean;
  error: IQaErrorInfo | null;
  reload: () => Promise<void>;
}

/**
 * Загрузка одного ресурса раздела. `resourceKey` — идентичность (null — не грузить);
 * при смене ключа данные сбрасываются, устаревшие ответы отбрасываются.
 * `load` можно передавать новым замыканием: актуальная версия берётся из ref.
 */
export function useQaResource<T>(
  resourceKey: string | null,
  load: () => Promise<T>,
): IQaResource<T> {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(resourceKey !== null);
  const [error, setError] = useState<IQaErrorInfo | null>(null);
  const loadRef = useRef(load);
  loadRef.current = load;
  const keyRef = useRef(resourceKey);
  keyRef.current = resourceKey;
  const seqRef = useRef(0);

  const run = useCallback(async (silent: boolean) => {
    const key = keyRef.current;
    const seq = ++seqRef.current;
    if (key === null) {
      setData(null);
      setLoading(false);
      return;
    }
    if (!silent) setLoading(true);
    try {
      const next = await loadRef.current();
      if (seq !== seqRef.current) return;
      setData(next);
      setError(null);
    } catch (err) {
      if (seq !== seqRef.current) return;
      setError(getQaErrorInfo(err));
    } finally {
      if (seq === seqRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    setData(null);
    setError(null);
    void run(false);
    return () => {
      seqRef.current += 1;
    };
  }, [resourceKey, run]);

  const reload = useCallback(() => run(true), [run]);

  // Первый рендер после смены ключа: эффект ещё не взвёл loading — считаем загрузкой, чтобы не мигали пустые/ошибочные экраны.
  const pending = resourceKey !== null && data === null && error === null;
  return { data, loading: loading || pending, error, reload };
}
