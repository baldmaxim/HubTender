import { fetchQaAttachmentBlob } from '../../../../lib/api/tenderQa';

/** Сохранение байтов в файл через временную ссылку. */
export const saveBlobAsFile = (blob: Blob, fileName: string): void => {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
};

/** Скачивание вложения: байты через apiFetch (Bearer), затем временная ссылка. */
export const downloadQaAttachment = async (
  tenderNumber: string,
  attachmentId: string,
  fileName: string,
): Promise<void> => {
  const blob = await fetchQaAttachmentBlob(tenderNumber, attachmentId);
  saveBlobAsFile(blob, fileName);
};
