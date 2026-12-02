import { useCallback, useRef, useState } from 'react';
import { getKpErrorInfo, uploadKpFile } from '../../../../../lib/api/tenderKp';

export type KpUploadStatus = 'pending' | 'uploading' | 'done' | 'error';

export interface IKpQueueItem {
  key: string;
  file: File;
  status: KpUploadStatus;
  error: string | null;
}

let counter = 0;
const nextKey = (): string => {
  counter += 1;
  return `kp-${Date.now()}-${counter}`;
};

export interface IKpUploadQueue {
  items: IKpQueueItem[];
  running: boolean;
  add: (files: File[]) => void;
  remove: (key: string) => void;
  reset: () => void;
  /** Последовательная загрузка ожидающих и упавших файлов; возвращает число успешных. */
  start: (number: string, folder: string) => Promise<number>;
}

/** Очередь загрузки КП: файлы по одному, статус у каждого. */
export const useKpUploadQueue = (): IKpUploadQueue => {
  const [items, setItems] = useState<IKpQueueItem[]>([]);
  const [running, setRunning] = useState(false);
  const itemsRef = useRef<IKpQueueItem[]>([]);

  const commit = useCallback((next: IKpQueueItem[]) => {
    itemsRef.current = next;
    setItems(next);
  }, []);

  const patch = useCallback(
    (key: string, change: Partial<IKpQueueItem>) => {
      commit(itemsRef.current.map((it) => (it.key === key ? { ...it, ...change } : it)));
    },
    [commit],
  );

  const add = useCallback(
    (files: File[]) => {
      const fresh = files.map<IKpQueueItem>((file) => ({ key: nextKey(), file, status: 'pending', error: null }));
      commit([...itemsRef.current, ...fresh]);
    },
    [commit],
  );

  const remove = useCallback(
    (key: string) => commit(itemsRef.current.filter((it) => it.key !== key)),
    [commit],
  );

  const reset = useCallback(() => commit([]), [commit]);

  const start = useCallback(
    async (number: string, folder: string): Promise<number> => {
      setRunning(true);
      let ok = 0;
      const todo = itemsRef.current.filter((it) => it.status === 'pending' || it.status === 'error');
      for (const it of todo) {
        patch(it.key, { status: 'uploading', error: null });
        try {
          await uploadKpFile(number, folder, it.file);
          patch(it.key, { status: 'done' });
          ok += 1;
        } catch (err) {
          patch(it.key, { status: 'error', error: getKpErrorInfo(err).message });
        }
      }
      setRunning(false);
      return ok;
    },
    [patch],
  );

  return { items, running, add, remove, reset, start };
};
