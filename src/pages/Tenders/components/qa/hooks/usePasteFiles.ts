import { RefObject, useEffect, useRef } from 'react';
import { App } from 'antd';
import { filesFromClipboard } from '../qaFiles';
import { MAX_ATTACHMENT_BYTES } from '../qaFormat';

interface IPasteOptions {
  /** Ловить вставку и когда фокус не в поле (на body) — для строки добавления. */
  fallbackToBody?: boolean;
  enabled?: boolean;
}

/**
 * Вставка файлов и скриншотов из буфера (Ctrl+V) в пределах контейнера scopeRef.
 * Слушает document: вставка внутри контейнера (любое поле, кнопка, пустое место) и, если fallbackToBody,
 * вставка при фокусе на body. Файлы больше 15 МБ отклоняются с сообщением. preventDefault — только когда
 * подходящий файл принят: вставка обычного текста не ломается.
 */
export const usePasteFiles = (
  scopeRef: RefObject<HTMLElement>,
  onFiles: (files: File[]) => void,
  { fallbackToBody = false, enabled = true }: IPasteOptions = {},
): void => {
  const { message } = App.useApp();
  const handlerRef = useRef(onFiles);
  useEffect(() => {
    handlerRef.current = onFiles;
  });

  useEffect(() => {
    if (!enabled) return undefined;
    const onPaste = (e: ClipboardEvent) => {
      const target = e.target;
      const scope = scopeRef.current;
      if (!(target instanceof Node) || !scope) return;
      const inScope = scope.contains(target);
      const onBody = fallbackToBody && (target === document.body || target === document.documentElement);
      if (!inScope && !onBody) return;
      const files = filesFromClipboard(e.clipboardData);
      if (files.length === 0) return;
      const accepted = files.filter((f) => f.size <= MAX_ATTACHMENT_BYTES);
      files.filter((f) => f.size > MAX_ATTACHMENT_BYTES).forEach((f) => message.error(`«${f.name}» больше 15 МБ`));
      if (accepted.length === 0) return;
      e.preventDefault();
      handlerRef.current(accepted);
    };
    document.addEventListener('paste', onPaste);
    return () => document.removeEventListener('paste', onPaste);
  }, [scopeRef, fallbackToBody, enabled, message]);
};
