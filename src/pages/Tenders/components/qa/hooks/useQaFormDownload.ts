import { useCallback, useState } from 'react';
import { App } from 'antd';
import { fetchQaFormBlob, getQaErrorInfo, getQaFormFileName } from '../../../../../lib/api/tenderQa';
import { saveBlobAsFile } from '../qaDownload';

/** Скачивание полной формы для заказчика (xlsx): без побочных эффектов, доступно всем участникам. */
export const useQaFormDownload = (tenderNumber: string): { download: () => Promise<void>; loading: boolean } => {
  const { message } = App.useApp();
  const [loading, setLoading] = useState(false);

  const download = useCallback(async () => {
    setLoading(true);
    try {
      const blob = await fetchQaFormBlob(tenderNumber);
      saveBlobAsFile(blob, getQaFormFileName(tenderNumber));
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setLoading(false);
    }
  }, [tenderNumber, message]);

  return { download, loading };
};
