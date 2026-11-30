// Клиент переноса из Google-таблицы — только координатор.
// /api/v1/tender-qa/{number}/legacy/preview | apply

import { apiFetch } from './client';
import type { IQaLegacyApplyOptions, IQaLegacyApplyResult, IQaLegacyPreview } from './tenderQaLegacy.types';

const FILE_TIMEOUT_MS = 120_000;

const base = (number: string): string => `/api/v1/tender-qa/${encodeURIComponent(number)}/legacy`;

/** Предпросмотр: в БД ничего не пишется. Пустые коллекции Go (null) приводим к массивам. */
export async function previewQaLegacy(number: string, file: File): Promise<IQaLegacyPreview> {
  const form = new FormData();
  form.append('file', file, file.name);
  const res = await apiFetch<{ data: IQaLegacyPreview }>(`${base(number)}/preview`, {
    method: 'POST',
    body: form,
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return {
    ...res.data,
    sheets: (res.data.sheets ?? []).map((s) => ({ ...s, groups: s.groups ?? [] })),
    disputed: res.data.disputed ?? [],
    changed_items: res.data.changed_items ?? [],
  };
}

/** Запись: тот же файл + options. 409 QA_LEGACY_CHANGED — файл изменился после предпросмотра (текст сервера). */
export async function applyQaLegacy(
  number: string,
  file: File,
  options: IQaLegacyApplyOptions,
): Promise<IQaLegacyApplyResult> {
  const form = new FormData();
  form.append('file', file, file.name);
  form.append('options', JSON.stringify(options));
  const res = await apiFetch<{ data: IQaLegacyApplyResult }>(`${base(number)}/apply`, {
    method: 'POST',
    body: form,
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return {
    ...res.data,
    skipped_sheets: res.data.skipped_sheets ?? [],
    skipped_items: res.data.skipped_items ?? [],
  };
}
