// Клиент «КП тендера» — Go BFF. /api/v1/tender-kp/{number}/files (см. docs/TENDER_KP.md).
// {number} — номер тендера без версии расчёта (в пути кодируется encodeURIComponent).

import { apiFetch } from './client';

export interface ITenderKpFile {
  id: string;
  /** Относительный путь раздела («Механика», «14-15/Гидроизоляция»); '' — без раздела. */
  folder: string;
  file_name: string;
  mime: string;
  size_bytes: number;
  sha256: string;
  origin: 'portal' | 'gdrive';
  source_modified_at: string | null;
  created_at: string;
  created_by_name: string | null;
  can_delete: boolean;
}

export interface ITenderKpList {
  can_upload: boolean;
  files: ITenderKpFile[];
}

/** Код 409: файл с таким именем уже есть в этом разделе. */
export const KP_FILE_EXISTS_CODE = 'kp_file_exists';

/** Файлы до 300 МБ: запас на медленный канал. */
const FILE_TIMEOUT_MS = 30 * 60_000;
const LIST_TIMEOUT_MS = 30_000;

const base = (number: string): string => `/api/v1/tender-kp/${encodeURIComponent(number)}/files`;

interface IApiErrorLike {
  status?: number;
  message?: string;
  body?: { code?: string; detail?: string; error?: { code?: string; message?: string } };
}

export interface IKpErrorInfo {
  status: number | null;
  code: string | null;
  message: string;
}

/** Статус, код и понятный русский текст ошибки запроса КП. */
export const getKpErrorInfo = (err: unknown): IKpErrorInfo => {
  const e = (err ?? {}) as IApiErrorLike;
  const status = typeof e.status === 'number' ? e.status : null;
  const code = e.body?.code ?? e.body?.error?.code ?? null;
  const serverText = e.body?.error?.message ?? e.body?.detail ?? (err instanceof Error ? err.message : '');
  if (status === 409 && code === KP_FILE_EXISTS_CODE) {
    return { status, code, message: 'Файл с таким именем уже есть в этом разделе' };
  }
  if (status === 413) return { status, code, message: 'Файл больше 300 МБ' };
  if (status === 503) {
    return { status, code, message: 'Хранилище файлов временно недоступно, попробуйте позже' };
  }
  if (status === 404) return { status, code, message: 'Не найдено (номер тендера или файл)' };
  if (status === 403) return { status, code, message: 'Недостаточно прав' };
  const aborted = err instanceof Error && (err.name === 'TimeoutError' || err.name === 'AbortError');
  if (aborted) return { status, code, message: 'Превышено время ожидания ответа сервера' };
  return { status, code, message: serverText || 'Ошибка запроса' };
};

/** Ответ без обёртки (по контракту); {data: …} тоже принимаем. */
const unwrap = <T>(res: T | { data: T }): T =>
  res !== null && typeof res === 'object' && 'data' in (res as object) ? (res as { data: T }).data : (res as T);

export async function listKpFiles(number: string): Promise<ITenderKpList> {
  const res = await apiFetch<ITenderKpList | { data: ITenderKpList }>(base(number), {
    timeoutMs: LIST_TIMEOUT_MS,
  });
  const list = unwrap(res);
  return { can_upload: list.can_upload === true, files: list.files ?? [] };
}

/** Загрузка одного файла. Порядок полей формы важен: folder — до file. */
export async function uploadKpFile(number: string, folder: string, file: File): Promise<ITenderKpFile> {
  const form = new FormData();
  form.append('folder', folder);
  form.append('file', file, file.name);
  const res = await apiFetch<ITenderKpFile | { data: ITenderKpFile }>(base(number), {
    method: 'POST',
    body: form,
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return unwrap(res);
}

/** Байты файла через apiFetch (Bearer); inline — для pdf и картинок. */
export function fetchKpFileBlob(number: string, id: string, inline = false): Promise<Blob> {
  return apiFetch<Blob>(`${base(number)}/${encodeURIComponent(id)}${inline ? '?inline=1' : ''}`, {
    asBlob: true,
    timeoutMs: FILE_TIMEOUT_MS,
  });
}

export async function deleteKpFile(number: string, id: string): Promise<void> {
  await apiFetch<undefined>(`${base(number)}/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    timeoutMs: LIST_TIMEOUT_MS,
  });
}

/** 0 — бессрочно (постоянная ссылка файла). */
export type KpShareTtlDays = 0 | 1 | 7 | 30;

export type KpShareStatus = 'active' | 'expired' | 'revoked';

/** Ответ создания ссылки: url полный. Ссылка со сроком видна только здесь, постоянная — всегда. */
export interface IKpShareCreated {
  id: string;
  url: string;
  /** null — бессрочно. */
  expires_at: string | null;
}

export interface IKpShareLink {
  id: string;
  /** Адрес живой постоянной ссылки; у прочих null. */
  url: string | null;
  /** null — бессрочно. */
  expires_at: string | null;
  created_at: string;
  created_by_name: string | null;
  revoked_at: string | null;
  open_count: number;
  last_opened_at: string | null;
  can_revoke: boolean;
  status: KpShareStatus;
}

/** Постоянная ссылка файла. */
export interface IKpShareFileUrl {
  file_id: string;
  url: string;
}

/** Постоянные ссылки всех файлов тендера; недостающие сервер создаёт. */
export async function ensureKpShareLinks(number: string): Promise<IKpShareFileUrl[]> {
  const res = await apiFetch<{ links: IKpShareFileUrl[] } | { data: { links: IKpShareFileUrl[] } }>(
    `/api/v1/tender-kp/${encodeURIComponent(number)}/share-links`,
    { method: 'POST', timeoutMs: LIST_TIMEOUT_MS },
  );
  return unwrap(res).links ?? [];
}

const shareBase = (number: string, id: string): string => `${base(number)}/${encodeURIComponent(id)}/share-links`;

export async function createKpShareLink(number: string, id: string, ttlDays: KpShareTtlDays): Promise<IKpShareCreated> {
  const res = await apiFetch<IKpShareCreated | { data: IKpShareCreated }>(shareBase(number, id), {
    method: 'POST',
    body: JSON.stringify({ ttl_days: ttlDays }),
    timeoutMs: LIST_TIMEOUT_MS,
  });
  return unwrap(res);
}

export async function listKpShareLinks(number: string, id: string): Promise<IKpShareLink[]> {
  const res = await apiFetch<{ items: IKpShareLink[] } | { data: { items: IKpShareLink[] } }>(shareBase(number, id), {
    timeoutMs: LIST_TIMEOUT_MS,
  });
  return unwrap(res).items ?? [];
}

export async function revokeKpShareLink(number: string, id: string, linkId: string): Promise<void> {
  await apiFetch<undefined>(`${shareBase(number, id)}/${encodeURIComponent(linkId)}`, {
    method: 'DELETE',
    timeoutMs: LIST_TIMEOUT_MS,
  });
}
