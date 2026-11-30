import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchQaPositions } from '../../../../../lib/api/tenderQa';
import type { IQaPosition } from '../../../../../lib/api/tenderQa.types';

const DEBOUNCE_MS = 300;

/**
 * Поиск позиций Заказчика для выбора в вопросе. `available` — есть ли вообще позиции
 * (пустой ответ на пустой запрос → поле скрывают); null — ещё грузим.
 */
export const useQaPositionSearch = (tenderNumber: string) => {
  const [options, setOptions] = useState<IQaPosition[]>([]);
  const [available, setAvailable] = useState<boolean | null>(null);
  const [loading, setLoading] = useState(false);
  const timerRef = useRef<number | null>(null);
  const seqRef = useRef(0);

  const load = useCallback(
    async (q: string, initial: boolean) => {
      const seq = ++seqRef.current;
      setLoading(true);
      try {
        const rows = await fetchQaPositions(tenderNumber, q);
        if (seq !== seqRef.current) return;
        setOptions(rows);
        if (initial) setAvailable(rows.length > 0);
      } catch {
        if (seq !== seqRef.current) return;
        setOptions([]);
        if (initial) setAvailable(false);
      } finally {
        if (seq === seqRef.current) setLoading(false);
      }
    },
    [tenderNumber],
  );

  useEffect(() => {
    void load('', true);
    return () => {
      seqRef.current += 1;
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    };
  }, [load]);

  const search = useCallback(
    (q: string) => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
      timerRef.current = window.setTimeout(() => void load(q.trim(), false), DEBOUNCE_MS);
    },
    [load],
  );

  return { options, available, loading, search };
};
