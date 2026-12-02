import { useCallback, useEffect, useRef, useState } from 'react';
import { getKpErrorInfo, listKpFiles } from '../../../../../lib/api/tenderKp';
import type { ITenderKpList } from '../../../../../lib/api/tenderKp';

export interface ITenderKpFiles {
  data: ITenderKpList | null;
  loading: boolean;
  error: string | null;
  reload: () => Promise<void>;
}

/** Список КП тендера; number === null — не грузить (вкладка не открыта). */
export const useTenderKpFiles = (number: string | null): ITenderKpFiles => {
  const [data, setData] = useState<ITenderKpList | null>(null);
  const [loading, setLoading] = useState(number !== null);
  const [error, setError] = useState<string | null>(null);
  const seqRef = useRef(0);

  const run = useCallback(
    async (silent: boolean) => {
      const seq = ++seqRef.current;
      if (number === null) {
        setData(null);
        setLoading(false);
        return;
      }
      if (!silent) setLoading(true);
      try {
        const next = await listKpFiles(number);
        if (seq !== seqRef.current) return;
        setData(next);
        setError(null);
      } catch (err) {
        if (seq !== seqRef.current) return;
        setError(getKpErrorInfo(err).message);
      } finally {
        if (seq === seqRef.current) setLoading(false);
      }
    },
    [number],
  );

  useEffect(() => {
    setData(null);
    setError(null);
    void run(false);
    return () => {
      seqRef.current += 1;
    };
  }, [run]);

  const reload = useCallback(() => run(true), [run]);
  return { data, loading, error, reload };
};
