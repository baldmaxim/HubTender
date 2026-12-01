import { MAX_ATTACHMENT_BYTES } from './qaFormat';

export interface IQueuedFile {
  key: string;
  file: File;
  external: boolean;
}

const pad = (n: number): string => String(n).padStart(2, '0');

const IMAGE_EXT: Record<string, string> = { 'image/jpeg': 'jpg', 'image/png': 'png', 'image/gif': 'gif', 'image/webp': 'webp' };

/** Имя вставленного скриншота: «Скриншот ГГГГ-ММ-ДД ЧЧ-ММ-СС.png» (при нескольких за секунду — с номером). */
const screenshotName = (file: File, index: number): string => {
  const d = new Date();
  const date = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  const time = `${pad(d.getHours())}-${pad(d.getMinutes())}-${pad(d.getSeconds())}`;
  const ext = IMAGE_EXT[file.type] ?? 'png';
  return `Скриншот ${date} ${time}${index > 0 ? ` (${index + 1})` : ''}.${ext}`;
};

/**
 * Файлы из буфера обмена: clipboardData.files и clipboardData.items (kind === 'file'), без дублей.
 * Картинки без имени (image.png) получают имя «Скриншот …». Пусто — в буфере нет файлов (только текст).
 */
export const filesFromClipboard = (data: DataTransfer | null): File[] => {
  if (!data) return [];
  const all: File[] = Array.from(data.files);
  Array.from(data.items ?? []).forEach((it) => {
    if (it.kind !== 'file') return;
    const f = it.getAsFile();
    if (f) all.push(f);
  });
  const seen = new Set<string>();
  const unique = all.filter((f) => {
    const key = `${f.type}|${f.size}|${f.name}`;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
  let shots = 0;
  return unique.map((f) => {
    const unnamed = f.name === '' || /^image\.\w+$/i.test(f.name);
    if (!f.type.startsWith('image/') || !unnamed) return f;
    const named = new File([f], screenshotName(f, shots), { type: f.type, lastModified: f.lastModified });
    shots += 1;
    return named;
  });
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
