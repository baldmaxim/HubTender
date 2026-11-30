// Клиент импорта ответов заказчика (Excel и письма) — только координатор.
// /api/v1/tender-qa/{number}/imports…

import { apiFetch } from './client';
import type {
  IQaConfirmResult,
  IQaImportDetail,
  IQaImportEmailInput,
  IQaImportParseInput,
  IQaImportResult,
  IQaImportRow,
  IQaImportRowPatch,
  IQaImportSheet,
  IQaSource,
  IQaXlsxUpload,
} from './tenderQaPackages.types';

const FILE_TIMEOUT_MS = 120_000;

const base = (number: string): string => `/api/v1/tender-qa/${encodeURIComponent(number)}/imports`;

/** Пустые коллекции Go приходят как null — приводим к массивам один раз здесь. */
const normalizeRow = (row: IQaImportRow): IQaImportRow => ({
  ...row,
  proposed_question_ids: row.proposed_question_ids ?? [],
  candidates: row.candidates ?? [],
  images: row.images ?? [],
});

const normalizeSheet = (sheet: IQaImportSheet): IQaImportSheet => ({
  ...sheet,
  rows_preview: sheet.rows_preview ?? [],
  detected: { ...sheet.detected, columns: sheet.detected?.columns ?? {} },
});

export async function fetchQaImports(number: string): Promise<IQaSource[]> {
  const res = await apiFetch<{ data: IQaSource[] }>(base(number));
  return res.data ?? [];
}

export async function fetchQaImport(number: string, sid: string): Promise<IQaImportDetail> {
  const res = await apiFetch<{ data: IQaImportDetail }>(`${base(number)}/${encodeURIComponent(sid)}`, {
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return { ...res.data, rows: (res.data.rows ?? []).map(normalizeRow) };
}

/** Загрузка ответного Excel (multipart, поле file). Повтор того же файла → duplicate=true. */
export async function uploadQaImportXlsx(number: string, file: File): Promise<IQaXlsxUpload> {
  const form = new FormData();
  form.append('file', file, file.name);
  const res = await apiFetch<{ data: IQaXlsxUpload }>(`${base(number)}/xlsx`, {
    method: 'POST',
    body: form,
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return { ...res.data, sheets: (res.data.sheets ?? []).map(normalizeSheet) };
}

/** Письмо с ответами (только текст). Повтор → duplicate=true. */
export async function createQaImportEmail(number: string, payload: IQaImportEmailInput): Promise<IQaImportResult> {
  const res = await apiFetch<{ data: IQaImportResult }>(`${base(number)}/email`, {
    method: 'POST',
    body: JSON.stringify(payload),
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return { ...res.data, rows: (res.data.rows ?? []).map(normalizeRow) };
}

/** Разбор: пересобирает pending-строки (для письма — только package_id). */
export async function parseQaImport(
  number: string,
  sid: string,
  payload: IQaImportParseInput,
): Promise<IQaImportResult> {
  const res = await apiFetch<{ data: IQaImportResult }>(`${base(number)}/${encodeURIComponent(sid)}/parse`, {
    method: 'POST',
    body: JSON.stringify(payload),
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return { ...res.data, rows: (res.data.rows ?? []).map(normalizeRow) };
}

/** Правка строки: передавайте только изменённые ключи. */
export async function patchQaImportRow(
  number: string,
  sid: string,
  rowId: string,
  patch: IQaImportRowPatch,
): Promise<IQaImportRow> {
  const res = await apiFetch<{ data: IQaImportRow }>(
    `${base(number)}/${encodeURIComponent(sid)}/rows/${encodeURIComponent(rowId)}`,
    { method: 'PATCH', body: JSON.stringify(patch) },
  );
  return normalizeRow(res.data);
}

/** Подтверждение выбранных строк (до 1000 за раз). */
export async function confirmQaImportRows(
  number: string,
  sid: string,
  rowIds: string[],
): Promise<IQaConfirmResult> {
  const res = await apiFetch<{ data: IQaConfirmResult }>(`${base(number)}/${encodeURIComponent(sid)}/confirm`, {
    method: 'POST',
    body: JSON.stringify({ row_ids: rowIds }),
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return { ...res.data, skipped_rows: res.data.skipped_rows ?? [] };
}
