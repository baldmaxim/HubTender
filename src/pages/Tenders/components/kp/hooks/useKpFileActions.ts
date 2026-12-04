import { useCallback, useState } from 'react';
import { App } from 'antd';
import { deleteKpFile, fetchKpFileBlob, getKpErrorInfo } from '../../../../../lib/api/tenderKp';
import type { ITenderKpFile } from '../../../../../lib/api/tenderKp';
import { saveBlobAsFile } from '../../qa/qaDownload';
import { previewKind } from '../kpFormat';

export interface IKpFileActions {
  /** id файла, с которым сейчас идёт операция. */
  busyId: string | null;
  /** Файл в окне предпросмотра; null — окно закрыто. */
  preview: ITenderKpFile | null;
  closePreview: () => void;
  /** pdf, картинки и таблицы — в окне предпросмотра, остальное скачивается. */
  open: (file: ITenderKpFile) => Promise<void>;
  download: (file: ITenderKpFile) => Promise<void>;
  remove: (file: ITenderKpFile) => Promise<void>;
}

/** Открытие/скачивание и удаление файлов КП; reload — обновить список после удаления. */
export const useKpFileActions = (number: string, reload: () => Promise<void>): IKpFileActions => {
  const { message } = App.useApp();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [preview, setPreview] = useState<ITenderKpFile | null>(null);

  const download = useCallback(
    async (file: ITenderKpFile) => {
      setBusyId(file.id);
      try {
        saveBlobAsFile(await fetchKpFileBlob(number, file.id, false), file.file_name);
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      } finally {
        setBusyId(null);
      }
    },
    [number, message],
  );

  const open = useCallback(
    async (file: ITenderKpFile) => {
      if (previewKind(file.file_name, file.mime) !== null) {
        setPreview(file);
        return;
      }
      await download(file);
    },
    [download],
  );

  const closePreview = useCallback(() => setPreview(null), []);

  const remove = useCallback(
    async (file: ITenderKpFile) => {
      setBusyId(file.id);
      try {
        await deleteKpFile(number, file.id);
        message.success('Файл удалён');
        await reload();
      } catch (err) {
        message.error(getKpErrorInfo(err).message);
      } finally {
        setBusyId(null);
      }
    },
    [number, reload, message],
  );

  return { busyId, preview, closePreview, open, download, remove };
};
