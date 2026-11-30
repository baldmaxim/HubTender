import { useCallback, useLayoutEffect, useState } from 'react';

/**
 * Ширина элемента (px) и callback-ref для него; обновляется при изменении размера.
 * 0 — элемент ещё не смонтирован или скрыт (display: none, вкладка не активна).
 */
export const useElementWidth = (): [(el: HTMLElement | null) => void, number] => {
  const [element, setElement] = useState<HTMLElement | null>(null);
  const [width, setWidth] = useState(0);
  const ref = useCallback((el: HTMLElement | null) => setElement(el), []);
  useLayoutEffect(() => {
    if (!element) return undefined;
    setWidth(element.clientWidth);
    const observer = new ResizeObserver(() => setWidth(element.clientWidth));
    observer.observe(element);
    return () => observer.disconnect();
  }, [element]);
  return [ref, width];
};
