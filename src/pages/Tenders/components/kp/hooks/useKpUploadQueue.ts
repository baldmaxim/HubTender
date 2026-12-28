import { useCallback, useRef, useState } from 'react';
import { getKpErrorInfo, uploadKpFile } from '../../../../../lib/api/tenderKp';
import type { IKpLinkFile } from '../kpLinks';

export type KpUploadStatus = 'pending' | 'uploading' | 'done' | 'error';

export interface IKpQueueItem {
  key: string;
  file: File;
  /** Раздел файла; не задан — берётся раздел, переданный в start. */
  folder?: string;
  status: KpUploadStatus;
  error: string | null;
  /** Сохранённый файл (после загрузки): id для ссылки, раздел и имя — как их записал сервер. */
  uploaded?: IKpLinkFile;
}

let counter = 0;
const nextKey = (): string => {
  counter += 1;
  return `kp-${Date.now()}-${counter}`;
};

export interface IKpUploadQueue {
  items: IKpQueueItem[];
  running: boolean;
  add: (files: File[], folder?: string) => void;
  remove: (key: string) => void;
  reset: () => void;
  /**
   * Последовательная загрузка ожидающих и упавших файлов; возвращает число успешных.
   * Файлы, добавленные во время загрузки, подхватываются тем же проходом; повторный вызов при активном проходе вернёт 0.
   */
  start: (number: string, folder: string) => Promise<number>;
}

/** Очередь загрузки КП: файлы по одному, статус у каждого. */
export const useKpUploadQueue = (): IKpUploadQueue => {
  const [items, setItems] = useState<IKpQueueItem[]>([]);
  const [running, setRunning] = useState(false);
  const itemsRef = useRef<IKpQueueItem[]>([]);
  const runningRef = useRef(false);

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
    (files: File[], folder?: string) => {
      const fresh = files.map<IKpQueueItem>((file) => ({ key: nextKey(), file, folder, status: 'pending', error: null }));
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
      if (runningRef.current) return 0;
      runningRef.current = true;
      setRunning(true);
      let ok = 0;
      const seen = new Set<string>();
      const nextItem = () =>
        itemsRef.current.find((it) => !seen.has(it.key) && (it.status === 'pending' || it.status === 'error'));
      for (let it = nextItem(); it; it = nextItem()) {
        seen.add(it.key);
        patch(it.key, { status: 'uploading', error: null });
        try {
          const saved = await uploadKpFile(number, it.folder ?? folder, it.file);
          const uploaded = { id: saved.id, folder: saved.folder, file_name: saved.file_name };
          patch(it.key, { status: 'done', uploaded });
          ok += 1;
        } catch (err) {
          patch(it.key, { status: 'error', error: getKpErrorInfo(err).message });
        }
      }
      runningRef.current = false;
      setRunning(false);
      return ok;
    },
    [patch],
  );

  return { items, running, add, remove, reset, start };
};
