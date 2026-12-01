import { MAX_ATTACHMENT_BYTES } from './qaFormat';

export interface IQueuedFile {
  key: string;
  file: File;
  external: boolean;
}

const pad = (n: number): string => String(n).padStart(2, '0');

const IMAGE_EXT: Record<string, string> = { 'image/jpeg': 'jpg', 'image/png': 'png', 'image/gif': 'gif', 'image/webp': 'webp' };

/** Имя вставленного скриншота: скрин-ГГГГММДД-ЧЧММ.png (при нескольких — с номером). */
const screenshotName = (file: File, index: number): string => {
  const d = new Date();
  const stamp = `${d.getFullYear()}${pad(d.getMonth() + 1)}${pad(d.getDate())}-${pad(d.getHours())}${pad(d.getMinutes())}`;
  const ext = IMAGE_EXT[file.type] ?? 'png';
  return `скрин-${stamp}${index > 0 ? `-${index + 1}` : ''}.${ext}`;
};

/** Файлы из буфера обмена (скриншоты получают понятное имя). Пусто — в буфере только текст. */
export const filesFromClipboard = (data: DataTransfer | null): File[] => {
  if (!data) return [];
  let files: File[] = Array.from(data.files);
  if (files.length === 0) {
    files = Array.from(data.items)
      .filter((it) => it.kind === 'file')
      .map((it) => it.getAsFile())
      .filter((f): f is File => f !== null);
  }
  return files.map((f, i) =>
    f.type.startsWith('image/') && (f.name === '' || /^image\.\w+$/i.test(f.name))
      ? new File([f], screenshotName(f, i), { type: f.type, lastModified: f.lastModified })
      : f,
  );
};

/** Добавляет файлы в очередь; слишком большие отклоняет через onReject. */
export const appendQueued = (
  current: IQueuedFile[],
  files: File[],
  external: boolean,
  onReject: (message: string) => void,
): IQueuedFile[] => {
  const added: IQueuedFile[] = [];
  files.forEach((file) => {
    if (file.size > MAX_ATTACHMENT_BYTES) {
      onReject(`«${file.name}» больше 15 МБ`);
      return;
    }
    added.push({ key: `${file.name}-${file.size}-${file.lastModified}-${Math.random()}`, file, external });
  });
  return added.length ? [...current, ...added] : current;
};
