import { useCallback, useState } from 'react';
import { App } from 'antd';
import { deleteKpFile, fetchKpFileBlob, getKpErrorInfo } from '../../../../../lib/api/tenderKp';
import type { ITenderKpFile } from '../../../../../lib/api/tenderKp';
import { saveBlobAsFile } from '../../qa/qaDownload';
import { isKpInline } from '../kpFormat';

export interface IKpFileActions {
  /** id файла, с которым сейчас идёт операция. */
  busyId: string | null;
  open: (file: ITenderKpFile) => Promise<void>;
  remove: (file: ITenderKpFile) => Promise<void>;
}

/** Открытие/скачивание и удаление файлов КП; reload — обновить список после удаления. */
export const useKpFileActions = (number: string, reload: () => Promise<void>): IKpFileActions => {
  const { message } = App.useApp();
  const [busyId, setBusyId] = useState<string | null>(null);

  const open = useCallback(
    async (file: ITenderKpFile) => {
      const inline = isKpInline(file);
      // Вкладку открываем сразу, в обработчике клика: после await Safari блокирует всплывающие окна.
      const win = inline ? window.open('', '_blank') : null;
      setBusyId(file.id);
      try {
        const blob = await fetchKpFileBlob(number, file.id, inline);
        if (inline && win) {
          const typed = blob.type ? blob : new Blob([blob], { type: file.mime });
          win.location.href = URL.createObjectURL(typed);
        } else {
          saveBlobAsFile(blob, file.file_name);
        }
      } catch (err) {
        win?.close();
        message.error(getKpErrorInfo(err).message);
      } finally {
        setBusyId(null);
      }
    },
    [number, message],
  );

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

  return { busyId, open, remove };
};
