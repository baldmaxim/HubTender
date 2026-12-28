import type { ITenderKpFile } from '../../../../lib/api/tenderKp';

export type KpFileKind = 'pdf' | 'excel' | 'word' | 'image' | 'archive' | 'other';

const EXT_KIND: Record<string, KpFileKind> = {
  pdf: 'pdf',
  xls: 'excel',
  xlsx: 'excel',
  xlsm: 'excel',
  csv: 'excel',
  ods: 'excel',
  doc: 'word',
  docx: 'word',
  odt: 'word',
  rtf: 'word',
  jpg: 'image',
  jpeg: 'image',
  png: 'image',
  gif: 'image',
  webp: 'image',
  bmp: 'image',
  zip: 'archive',
  rar: 'archive',
  '7z': 'archive',
  gz: 'archive',
  tar: 'archive',
};

const extOf = (fileName: string): string => {
  const dot = fileName.lastIndexOf('.');
  return dot < 0 ? '' : fileName.slice(dot + 1).toLowerCase();
};

export const getKpFileKind = (file: Pick<ITenderKpFile, 'file_name' | 'mime'>): KpFileKind => {
  const byExt = EXT_KIND[extOf(file.file_name)];
  if (byExt) return byExt;
  if (file.mime === 'application/pdf') return 'pdf';
  if (file.mime.startsWith('image/')) return 'image';
  return 'other';
};

export type KpPreviewKind = 'pdf' | 'image' | 'sheet';

const SHEET_EXT = new Set(['xlsx', 'xls', 'xlsm', 'csv']);
const IMAGE_MIME: Record<string, string> = {
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  png: 'image/png',
  gif: 'image/gif',
  webp: 'image/webp',
  bmp: 'image/bmp',
};

/** Что умеет предпросмотр на портале; null — файл только скачивается (doc, docx, архивы, dwg, rvt…). */
export const previewKind = (fileName: string, mime: string): KpPreviewKind | null => {
  const ext = extOf(fileName);
  if (ext === 'pdf') return 'pdf';
  if (ext in IMAGE_MIME) return 'image';
  if (SHEET_EXT.has(ext)) return 'sheet';
  if (mime === 'application/pdf') return 'pdf';
  if (mime.startsWith('image/')) return 'image';
  return null;
};

/** MIME для blob предпросмотра: по расширению, иначе из ответа/записи. */
export const previewMime = (fileName: string, mime: string): string => {
  const kind = previewKind(fileName, mime);
  if (kind === 'pdf') return 'application/pdf';
  if (kind === 'image') return IMAGE_MIME[extOf(fileName)] ?? mime;
  return mime;
};

export const NO_FOLDER_LABEL = 'Без раздела';

/** «14-15/Гидроизоляция» → «14-15 / Гидроизоляция»; '' → «Без раздела». */
export const folderLabel = (folder: string): string =>
  folder === '' ? NO_FOLDER_LABEL : folder.split('/').join(' / ');

export const kpFileDate = (file: Pick<ITenderKpFile, 'source_modified_at' | 'created_at'>): string =>
  file.source_modified_at ?? file.created_at;

export const kpFileSource = (file: Pick<ITenderKpFile, 'origin' | 'created_by_name'>): string =>
  file.origin === 'gdrive' ? 'Google Диск' : (file.created_by_name ?? '');

export interface IKpGroup<T> {
  folder: string;
  files: T[];
}

/** Группы по полной строке раздела, по алфавиту; «Без раздела» первой. */
export const groupKpFiles = <T extends Pick<ITenderKpFile, 'folder' | 'file_name'>>(files: T[]): IKpGroup<T>[] => {
  const map = new Map<string, T[]>();
  files.forEach((f) => {
    const list = map.get(f.folder);
    if (list) list.push(f);
    else map.set(f.folder, [f]);
  });
  return Array.from(map.entries())
    .sort(([a], [b]) => (a === b ? 0 : a === '' ? -1 : b === '' ? 1 : a.localeCompare(b, 'ru', { numeric: true })))
    .map(([folder, list]) => ({
      folder,
      files: [...list].sort((a, b) => a.file_name.localeCompare(b.file_name, 'ru', { numeric: true })),
    }));
};

/** Поиск по имени файла и разделу (без учёта регистра). */
export const filterKpFiles = (files: ITenderKpFile[], query: string): ITenderKpFile[] => {
  const q = query.trim().toLowerCase();
  if (!q) return files;
  return files.filter((f) => f.file_name.toLowerCase().includes(q) || f.folder.toLowerCase().includes(q));
};

export const formatTotalSize = (bytes: number): string => `${(bytes / 1024 / 1024).toFixed(1)} МБ`;

export const pluralFiles = (n: number): string => {
  const m10 = n % 10;
  const m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return 'файл';
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return 'файла';
  return 'файлов';
};

/** Стандартные типы затрат — подсказки раздела сверх тех, что уже есть у тендера. */
const STANDARD_FOLDERS = [
  'Нулевой цикл',
  'Монолит',
  'Металлические конструкции',
  'Кладка',
  'Гидроизоляция и кровля',
  'Фасады',
  'Отделка',
  'Двери, люки, ворота',
  'Механика',
  'ЭОМ',
  'Слаботочные системы',
  'ТХ',
  'Вертикальный транспорт',
  'Благоустройство',
];

/** Подсказки раздела: сначала разделы тендера, затем стандартные, которых у него ещё нет. */
export const kpFolderOptions = (folders: string[]): string[] => {
  const own = folders.filter((f) => f !== '');
  const taken = new Set(own.map((f) => f.toLowerCase()));
  return [...own, ...STANDARD_FOLDERS.filter((f) => !taken.has(f.toLowerCase()))];
};

export const MAX_KP_FILE_BYTES = 300 * 1024 * 1024;
