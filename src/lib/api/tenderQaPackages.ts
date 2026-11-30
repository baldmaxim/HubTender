// Клиент пакетов вопросов (формы для заказчика) — только координатор.
// /api/v1/tender-qa/{number}/packages…; номер тендера кодируется encodeURIComponent.

import { apiFetch } from './client';
import { getQaErrorInfo } from './tenderQa';
import type { IQaQuestionItem } from './tenderQa.types';
import type { IQaPackage, IQaPackageCreate, IQaPackageSend } from './tenderQaPackages.types';

const FILE_TIMEOUT_MS = 120_000;

const base = (number: string): string => `/api/v1/tender-qa/${encodeURIComponent(number)}/packages`;

/** Коды конфликтов пакетов (HTTP 409). */
export const QA_PACKAGE_CONFLICT_CODE = 'QA_PACKAGE_CONFLICT';
const QA_CONFLICT_CODE = 'QA_CONFLICT';

/** Пустые коллекции Go приходят как null — приводим к массивам один раз здесь. */
const normalizePackage = (pkg: IQaPackage): IQaPackage => ({ ...pkg, items: pkg.items ?? [] });

/** Текст ошибки для пользователя: 409 — с понятным пояснением и текстом сервера. */
export function getQaPackageErrorMessage(err: unknown): string {
  const info = getQaErrorInfo(err);
  if (info.status === 409 && info.code === QA_PACKAGE_CONFLICT_CODE) {
    return `Вопрос уже входит в другой пакет. ${info.message}`;
  }
  if (info.status === 409 && info.code === QA_CONFLICT_CODE) {
    return `Пакет изменил другой пользователь — список обновлён. ${info.message}`;
  }
  return info.message;
}

export async function fetchQaPackages(number: string): Promise<IQaPackage[]> {
  const res = await apiFetch<{ data: IQaPackage[] }>(base(number));
  return (res.data ?? []).map(normalizePackage);
}

/** Готовые к отправке outgoing-вопросы (ready, текущая версия не в живом пакете). */
export async function fetchQaPackageCandidates(number: string): Promise<IQaQuestionItem[]> {
  const res = await apiFetch<{ data: IQaQuestionItem[] }>(`${base(number)}/candidates`);
  return (res.data ?? []).map((q) => ({ ...q, packages: q.packages ?? [] }));
}

export async function fetchQaPackage(number: string, id: string): Promise<IQaPackage> {
  const res = await apiFetch<{ data: IQaPackage }>(`${base(number)}/${encodeURIComponent(id)}`);
  return normalizePackage(res.data);
}

/** Формирует пакет и хранит xlsx (статус formed). */
export async function createQaPackage(number: string, payload: IQaPackageCreate): Promise<IQaPackage> {
  const res = await apiFetch<{ data: IQaPackage }>(base(number), {
    method: 'POST',
    body: JSON.stringify(payload),
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return normalizePackage(res.data);
}

/** Байты сохранённого xlsx (всегда те же, что при формировании). */
export function fetchQaPackageFileBlob(number: string, id: string): Promise<Blob> {
  return apiFetch<Blob>(`${base(number)}/${encodeURIComponent(id)}/file`, {
    asBlob: true,
    timeoutMs: FILE_TIMEOUT_MS,
  });
}

/** Имя файла пакета: file_name с сервера, иначе «<номер> Вопросы пакет <N>.xlsx». */
export const getQaPackageFileName = (tenderNumber: string, pkg: Pick<IQaPackage, 'number' | 'file_name'>): string =>
  pkg.file_name?.trim() || `${tenderNumber} Вопросы пакет ${pkg.number}.xlsx`;

export async function sendQaPackage(
  number: string,
  id: string,
  rowVersion: number,
  payload: IQaPackageSend,
): Promise<IQaPackage> {
  const res = await apiFetch<{ data: IQaPackage }>(`${base(number)}/${encodeURIComponent(id)}/send`, {
    method: 'POST',
    body: JSON.stringify({ ...payload, row_version: rowVersion }),
  });
  return normalizePackage(res.data);
}

export async function cancelQaPackage(
  number: string,
  id: string,
  rowVersion: number,
  reason: string,
): Promise<IQaPackage> {
  const res = await apiFetch<{ data: IQaPackage }>(`${base(number)}/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason, row_version: rowVersion }),
  });
  return normalizePackage(res.data);
}
