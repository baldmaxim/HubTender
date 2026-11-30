import dayjs from 'dayjs';

export const formatDateTime = (iso: string | null | undefined): string =>
  iso ? dayjs(iso).format('DD.MM.YYYY HH:mm') : '';

export const formatDate = (iso: string | null | undefined): string =>
  iso ? dayjs(iso).format('DD.MM.YYYY') : '';

/** Ссылку подставляем в href только для http(s); иначе null — показывать текстом. */
export const safeHref = (url: string | null | undefined): string | null => {
  const value = (url ?? '').trim();
  return /^https?:\/\//i.test(value) ? value : null;
};

export const truncate = (text: string, max: number): string =>
  text.length > max ? `${text.slice(0, max - 1)}…` : text;

/** Подпись вопроса в списках выбора: «В-12 · начало текста». */
export const questionLabel = (seq: number, text: string): string => `В-${seq} · ${truncate(text.replace(/\s+/g, ' '), 80)}`;

export const formatFileSize = (bytes: number): string => {
  if (bytes < 1024) return `${bytes} Б`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} КБ`;
  return `${(bytes / 1024 / 1024).toFixed(1)} МБ`;
};

/** Раздел, шифр, лист одной строкой. */
export const questionRef = (q: {
  section: string | null;
  doc_cipher: string | null;
  doc_sheet: string | null;
}): string =>
  [q.section, q.doc_cipher, q.doc_sheet]
    .map((v) => (v ?? '').trim())
    .filter(Boolean)
    .join(', ');

/** Номер для людей: «В-12»; перенесённый — с исходным номером. */
export const questionNumber = (q: { seq: number }): string => `В-${q.seq}`;

export const MAX_ATTACHMENT_BYTES = 15 * 1024 * 1024;

export const QA_CONFLICT_MESSAGE = 'Запись изменил другой пользователь — показана актуальная версия';

/** Копирование в буфер (с запасным путём для http/старых браузеров). */
export const copyText = async (text: string): Promise<boolean> => {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const area = document.createElement('textarea');
    area.value = text;
    area.setAttribute('readonly', '');
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    let ok = false;
    try {
      ok = document.execCommand('copy');
    } catch {
      ok = false;
    }
    area.remove();
    return ok;
  }
};
