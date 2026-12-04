import { useEffect, useState } from 'react';
import { fetchKpFileBlob, getKpErrorInfo } from '../../../../../lib/api/tenderKp';
import type { ITenderKpFile } from '../../../../../lib/api/tenderKp';
import { previewKind, previewMime } from '../kpFormat';

export interface IKpPreviewState {
  status: 'idle' | 'loading' | 'error' | 'ready';
  /** Загруженные байты (для «Скачать» без повторного запроса и для таблиц). */
  blob: Blob | null;
  /** Blob URL для pdf/картинки; для таблиц null. Отзывается при смене файла и закрытии. */
  url: string | null;
  error: string | null;
}

const IDLE: IKpPreviewState = { status: 'idle', blob: null, url: null, error: null };

/** Загрузка файла КП для предпросмотра; file === null — ничего не держим, blob URL отозван. */
export const useKpPreviewBlob = (number: string, file: ITenderKpFile | null): IKpPreviewState => {
  const [state, setState] = useState<IKpPreviewState>(IDLE);

  useEffect(() => {
    if (!file) {
      setState(IDLE);
      return undefined;
    }
    let cancelled = false;
    let url: string | null = null;
    setState({ status: 'loading', blob: null, url: null, error: null });
    fetchKpFileBlob(number, file.id, true)
      .then((raw) => {
        if (cancelled) return;
        const blob = new Blob([raw], { type: previewMime(file.file_name, raw.type || file.mime) });
        if (previewKind(file.file_name, file.mime) !== 'sheet') url = URL.createObjectURL(blob);
        setState({ status: 'ready', blob, url, error: null });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        setState({ status: 'error', blob: null, url: null, error: getKpErrorInfo(err).message });
      });
    return () => {
      cancelled = true;
      if (url) URL.revokeObjectURL(url);
    };
  }, [number, file]);

  return state;
};
