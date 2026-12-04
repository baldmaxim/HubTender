import { useCallback, useEffect, useRef, useState } from 'react';
import type { DragEvent } from 'react';
import { App } from 'antd';
import { MAX_KP_FILE_BYTES } from '../kpFormat';

export interface IKpDropZone {
  /** Идёт перетаскивание файлов над областью. */
  dragging: boolean;
  /** Раздел группы под курсором; null — не над группой (файл уйдёт в корень). */
  hoverFolder: string | null;
  handlers: {
    onDragEnter: (e: DragEvent<HTMLElement>) => void;
    onDragOver: (e: DragEvent<HTMLElement>) => void;
    onDragLeave: (e: DragEvent<HTMLElement>) => void;
    onDrop: (e: DragEvent<HTMLElement>) => void;
  };
}

/** Только файлы и только внутри DOM зоны: события из порталов (модалки внутри вкладки) всплывают по React-дереву — их игнорируем. */
const hasFiles = (e: DragEvent<HTMLElement>): boolean =>
  e.target instanceof Node && e.currentTarget.contains(e.target) && Array.from(e.dataTransfer.types).includes('Files');

/** Раздел из ближайшего контейнера группы с data-kp-folder; null — курсор не над группой. */
const folderUnder = (target: EventTarget): string | null => {
  if (!(target instanceof Element)) return null;
  const group = target.closest('[data-kp-folder]');
  return group ? (group.getAttribute('data-kp-folder') ?? '') : null;
};

/** Файлы из drop без папок; папки пропускаются (webkitGetAsEntry). */
const collectDropped = (dt: DataTransfer): { files: File[]; hadFolder: boolean } => {
  const files: File[] = [];
  let hadFolder = false;
  const items = Array.from(dt.items ?? []).filter((it) => it.kind === 'file');
  if (items.length === 0) return { files: Array.from(dt.files), hadFolder };
  items.forEach((it) => {
    if (it.webkitGetAsEntry?.()?.isDirectory) {
      hadFolder = true;
      return;
    }
    const f = it.getAsFile();
    if (f) files.push(f);
  });
  return { files, hadFolder };
};

/**
 * Зона сброса файлов: оверлей при перетаскивании, раздел по группе под курсором.
 * onFiles получает проверенные файлы (без папок, до 300 МБ) и раздел ('' — корень).
 */
export const useKpDropZone = (enabled: boolean, onFiles: (files: File[], folder: string) => void): IKpDropZone => {
  const { message } = App.useApp();
  const [dragging, setDragging] = useState(false);
  const [hoverFolder, setHoverFolder] = useState<string | null>(null);
  const depthRef = useRef(0);

  const stop = useCallback(() => {
    depthRef.current = 0;
    setDragging(false);
    setHoverFolder(null);
  }, []);

  // Перетаскивание отменено/завершено вне зоны — сбросить оверлей.
  useEffect(() => {
    if (!dragging) return undefined;
    window.addEventListener('dragend', stop);
    window.addEventListener('drop', stop);
    return () => {
      window.removeEventListener('dragend', stop);
      window.removeEventListener('drop', stop);
    };
  }, [dragging, stop]);

  useEffect(() => {
    if (!enabled) stop();
  }, [enabled, stop]);

  const onDragEnter = (e: DragEvent<HTMLElement>) => {
    if (!enabled || !hasFiles(e)) return;
    e.preventDefault();
    depthRef.current += 1;
    setDragging(true);
    setHoverFolder(folderUnder(e.target));
  };

  const onDragOver = (e: DragEvent<HTMLElement>) => {
    if (!enabled || !hasFiles(e)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
    const next = folderUnder(e.target);
    setHoverFolder((prev) => (prev === next ? prev : next));
  };

  const onDragLeave = (e: DragEvent<HTMLElement>) => {
    if (!enabled || !hasFiles(e)) return;
    depthRef.current = Math.max(0, depthRef.current - 1);
    if (depthRef.current === 0) stop();
  };

  const onDrop = (e: DragEvent<HTMLElement>) => {
    if (!enabled || !hasFiles(e)) return;
    e.preventDefault();
    const folder = folderUnder(e.target) ?? '';
    const { files, hadFolder } = collectDropped(e.dataTransfer);
    stop();
    if (hadFolder) message.warning('Папки не поддерживаются — перетащите файлы');
    const accepted = files.filter((f) => f.size <= MAX_KP_FILE_BYTES);
    files.filter((f) => f.size > MAX_KP_FILE_BYTES).forEach((f) => message.error(`«${f.name}» больше 300 МБ`));
    if (accepted.length > 0) onFiles(accepted, folder);
  };

  return { dragging, hoverFolder, handlers: { onDragEnter, onDragOver, onDragLeave, onDrop } };
};
