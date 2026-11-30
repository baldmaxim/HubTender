import { useEffect, useRef } from 'react';

/** Вызывает reload при каждом изменении счётчика обновления (первый рендер пропускается). */
export const useQaRefreshing = (refreshKey: number, reload: () => Promise<void>): void => {
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    void reload();
  }, [refreshKey, reload]);
};
