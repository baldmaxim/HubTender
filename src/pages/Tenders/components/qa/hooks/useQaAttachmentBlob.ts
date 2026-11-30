import { useEffect, useState } from 'react';
import { fetchQaAttachmentBlob } from '../../../../../lib/api/tenderQa';

/**
 * Картинка вложения для <img>: прямой URL не подставит Authorization,
 * поэтому качаем через apiFetch и отдаём object URL (освобождается при размонтировании).
 */
export const useQaAttachmentBlobUrl = (
  tenderNumber: string,
  attachmentId: string,
): { url: string | null; failed: boolean } => {
  const [url, setUrl] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    let objectUrl: string | null = null;
    setUrl(null);
    setFailed(false);
    fetchQaAttachmentBlob(tenderNumber, attachmentId, true)
      .then((blob) => {
        if (cancelled) return;
        objectUrl = URL.createObjectURL(blob);
        setUrl(objectUrl);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [tenderNumber, attachmentId]);

  return { url, failed };
};
