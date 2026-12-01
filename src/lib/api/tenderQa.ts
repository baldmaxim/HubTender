// Клиент «Вопросов и уточнений» по тендеру — Go BFF.
// /api/v1/tender-qa/{number}/… и /api/v1/tender-registry/{id}/qa-anchor.
// {number} — номер тендера без версии расчёта (в пути кодируется encodeURIComponent).

import type {
  IQaAnchor,
  IQaAnswer,
  IQaAnswerCreate,
  IQaAttachmentMeta,
  IQaClarification,
  IQaClarificationFields,
  IQaClarificationFilter,
  IQaClarificationLinkInput,
  IQaDecisionPatch,
  IQaErrorInfo,
  IQaMe,
  IQaPosition,
  IQaQuestionCard,
  IQaQuestionCreate,
  IQaQuestionFields,
  IQaQuestionFilter,
  IQaQuestionFromClarification,
  IQaQuestionItem,
  IQaQuestionVersionCreate,
  IQaUser,
  QaAttachmentOwner,
  QaQuestionAction,
} from './tenderQa.types';
import { apiFetch } from './client';

/** Код ошибки конфликта версий (HTTP 409). */
export const QA_CONFLICT_CODE = 'QA_CONFLICT';

const FILE_TIMEOUT_MS = 120_000;

const base = (number: string): string => `/api/v1/tender-qa/${encodeURIComponent(number)}`;

interface IApiErrorLike {
  status?: number;
  message?: string;
  body?: {
    code?: string;
    detail?: string;
    error?: { code?: string; message?: string };
    current?: unknown;
  };
}

/** Статус, код домена (QA_*) и текст ошибки; 409 различаются по коду, не по статусу. */
export function getQaErrorInfo(err: unknown): IQaErrorInfo {
  const e = (err ?? {}) as IApiErrorLike;
  return {
    status: typeof e.status === 'number' ? e.status : null,
    code: e.body?.code ?? e.body?.error?.code ?? null,
    message:
      e.body?.error?.message ?? e.body?.detail ?? (err instanceof Error ? err.message : 'Ошибка запроса'),
  };
}

/** Актуальная запись из тела ошибки QA_CONFLICT или null, если это другая ошибка. */
export function getQaConflict<T>(err: unknown): T | null {
  const e = (err ?? {}) as IApiErrorLike;
  const code = e.body?.code ?? e.body?.error?.code;
  if (e.status !== 409 || code !== QA_CONFLICT_CODE || e.body?.current == null) return null;
  return e.body.current as T;
}

// ── Якорь, права, справочники ──

export async function fetchQaAnchor(registryId: string): Promise<IQaAnchor> {
  const res = await apiFetch<{ data: IQaAnchor }>(
    `/api/v1/tender-registry/${encodeURIComponent(registryId)}/qa-anchor`,
  );
  return res.data;
}

export async function fetchQaMe(number: string): Promise<IQaMe> {
  const res = await apiFetch<{ data: IQaMe }>(`${base(number)}/me`);
  return res.data;
}

export async function fetchQaUsers(number: string): Promise<IQaUser[]> {
  const res = await apiFetch<{ data: IQaUser[] }>(`${base(number)}/users`);
  return res.data ?? [];
}

export async function fetchQaPositions(number: string, q = ''): Promise<IQaPosition[]> {
  const qs = q ? `?q=${encodeURIComponent(q)}` : '';
  const res = await apiFetch<{ data: IQaPosition[] }>(`${base(number)}/positions${qs}`);
  return res.data ?? [];
}

// ── Вопросы ──

export async function fetchQaQuestions(
  number: string,
  filter: IQaQuestionFilter = {},
): Promise<IQaQuestionItem[]> {
  const params = new URLSearchParams();
  if (filter.status?.length) params.set('status', filter.status.join(','));
  if (filter.section) params.set('section', filter.section);
  if (filter.responsible_id) params.set('responsible_id', filter.responsible_id);
  if (filter.package_id) params.set('package_id', filter.package_id);
  if (filter.direction) params.set('direction', filter.direction);
  if (filter.q) params.set('q', filter.q);
  const qs = params.toString();
  const res = await apiFetch<{ data: IQaQuestionItem[] }>(
    `${base(number)}/questions${qs ? `?${qs}` : ''}`,
  );
  return res.data ?? [];
}

export async function fetchQaQuestion(number: string, id: string): Promise<IQaQuestionCard> {
  const res = await apiFetch<{ data: IQaQuestionCard }>(
    `${base(number)}/questions/${encodeURIComponent(id)}`,
  );
  const card = res.data;
  // Пустые коллекции могут прийти как null — приводим к массивам один раз здесь.
  return {
    ...card,
    versions: card.versions ?? [],
    answers: (card.answers ?? []).map((a) => ({
      ...a,
      sources: a.sources ?? [],
      attachments: a.attachments ?? [],
    })),
    packages: (card.packages ?? []).map((p) => ({ ...p, items: p.items ?? [] })),
    clarifications: card.clarifications ?? [],
    attachments: card.attachments ?? [],
    audit: card.audit ?? [],
  };
}

export async function createQaQuestion(
  number: string,
  payload: IQaQuestionCreate,
): Promise<IQaQuestionItem> {
  const res = await apiFetch<{ data: IQaQuestionItem }>(`${base(number)}/questions`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

/** Правка полей: передавайте только изменённые (иначе сервер сочтёт правку внешних полей). */
export async function patchQaQuestion(
  number: string,
  id: string,
  rowVersion: number,
  fields: Partial<IQaQuestionFields>,
): Promise<IQaQuestionItem> {
  const res = await apiFetch<{ data: IQaQuestionItem }>(
    `${base(number)}/questions/${encodeURIComponent(id)}`,
    { method: 'PATCH', body: JSON.stringify({ ...fields, row_version: rowVersion }) },
  );
  return res.data;
}

export async function runQaQuestionAction(
  number: string,
  id: string,
  rowVersion: number,
  action: QaQuestionAction,
  reason?: string,
): Promise<IQaQuestionItem> {
  const res = await apiFetch<{ data: IQaQuestionItem }>(
    `${base(number)}/questions/${encodeURIComponent(id)}/actions`,
    { method: 'POST', body: JSON.stringify({ action, reason, row_version: rowVersion }) },
  );
  return res.data;
}

/** Новая версия отправленного вопроса (sent|partial|answered) → статус «На проверке». */
export async function createQaQuestionVersion(
  number: string,
  id: string,
  rowVersion: number,
  payload: IQaQuestionVersionCreate,
): Promise<IQaQuestionItem> {
  const res = await apiFetch<{ data: IQaQuestionItem }>(
    `${base(number)}/questions/${encodeURIComponent(id)}/versions`,
    { method: 'POST', body: JSON.stringify({ ...payload, row_version: rowVersion }) },
  );
  return res.data;
}

export async function updateQaDecision(
  number: string,
  id: string,
  rowVersion: number,
  patch: IQaDecisionPatch,
): Promise<IQaQuestionItem> {
  const res = await apiFetch<{ data: IQaQuestionItem }>(
    `${base(number)}/questions/${encodeURIComponent(id)}/decision`,
    { method: 'PATCH', body: JSON.stringify({ ...patch, row_version: rowVersion }) },
  );
  return res.data;
}

/** Ручное внесение ответа заказчика (любой участник); статус вопроса меняет сервер. */
export async function createQaAnswer(
  number: string,
  id: string,
  payload: IQaAnswerCreate,
): Promise<IQaAnswer> {
  const res = await apiFetch<{ data: IQaAnswer }>(
    `${base(number)}/questions/${encodeURIComponent(id)}/answers`,
    { method: 'POST', body: JSON.stringify(payload) },
  );
  return { ...res.data, sources: res.data.sources ?? [], attachments: res.data.attachments ?? [] };
}

// ── Уточнения ──

export async function fetchQaClarifications(
  number: string,
  filter: IQaClarificationFilter = {},
): Promise<IQaClarification[]> {
  const params = new URLSearchParams();
  if (filter.kind) params.set('kind', filter.kind);
  if (filter.exec_status) params.set('exec_status', filter.exec_status);
  if (filter.q) params.set('q', filter.q);
  const qs = params.toString();
  const res = await apiFetch<{ data: IQaClarification[] }>(
    `${base(number)}/clarifications${qs ? `?${qs}` : ''}`,
  );
  return res.data ?? [];
}

export async function createQaClarification(
  number: string,
  payload: Partial<IQaClarificationFields> & Pick<IQaClarificationFields, 'kind' | 'section'>,
): Promise<IQaClarification> {
  const res = await apiFetch<{ data: IQaClarification }>(`${base(number)}/clarifications`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function patchQaClarification(
  number: string,
  id: string,
  rowVersion: number,
  fields: Partial<IQaClarificationFields>,
): Promise<IQaClarification> {
  const res = await apiFetch<{ data: IQaClarification }>(
    `${base(number)}/clarifications/${encodeURIComponent(id)}`,
    { method: 'PATCH', body: JSON.stringify({ ...fields, row_version: rowVersion }) },
  );
  return res.data;
}

export async function deleteQaClarification(
  number: string,
  id: string,
  rowVersion?: number,
): Promise<void> {
  const qs = rowVersion ? `?row_version=${rowVersion}` : '';
  await apiFetch<undefined>(`${base(number)}/clarifications/${encodeURIComponent(id)}${qs}`, {
    method: 'DELETE',
  });
}

/** Полная замена связей уточнения с вопросами (и конкретными ответами). */
export async function replaceQaClarificationLinks(
  number: string,
  id: string,
  links: IQaClarificationLinkInput[],
): Promise<IQaClarification> {
  const res = await apiFetch<{ data: IQaClarification }>(
    `${base(number)}/clarifications/${encodeURIComponent(id)}/links`,
    { method: 'PUT', body: JSON.stringify({ links }) },
  );
  return res.data;
}

/** Создаёт вопрос-черновик и связь с уточнением. parent_question_id не принимается. */
export async function createQaQuestionFromClarification(
  number: string,
  id: string,
  payload: Partial<Omit<IQaQuestionFields, 'parent_question_id'>> & { text: string },
): Promise<IQaQuestionFromClarification> {
  const res = await apiFetch<{ data: IQaQuestionFromClarification }>(
    `${base(number)}/clarifications/${encodeURIComponent(id)}/question`,
    { method: 'POST', body: JSON.stringify(payload) },
  );
  return res.data;
}

// ── Вложения ──

export async function uploadQaAttachment(
  number: string,
  params: { ownerType: QaAttachmentOwner; ownerId: string; isExternal?: boolean; file: File },
): Promise<IQaAttachmentMeta> {
  const form = new FormData();
  form.append('owner_type', params.ownerType);
  form.append('owner_id', params.ownerId);
  form.append('is_external', params.isExternal ? 'true' : 'false');
  form.append('file', params.file, params.file.name);
  const res = await apiFetch<{ data: IQaAttachmentMeta }>(`${base(number)}/attachments`, {
    method: 'POST',
    body: form,
    timeoutMs: FILE_TIMEOUT_MS,
  });
  return res.data;
}

/**
 * Путь вложения. disposition=inline сервер уважает только для png/jpeg/gif/webp.
 * Прямой URL в <img>/<a> не подставит Authorization — байты берите через fetchQaAttachmentBlob.
 */
export function getQaAttachmentUrl(number: string, id: string, inline = false): string {
  return `${base(number)}/attachments/${encodeURIComponent(id)}${inline ? '?disposition=inline' : ''}`;
}

/** Байты вложения через apiFetch (с авторизацией); inline — для превью картинок. */
export function fetchQaAttachmentBlob(number: string, id: string, inline = false): Promise<Blob> {
  return apiFetch<Blob>(getQaAttachmentUrl(number, id, inline), {
    asBlob: true,
    timeoutMs: FILE_TIMEOUT_MS,
  });
}

export async function deleteQaAttachment(number: string, id: string): Promise<void> {
  await apiFetch<undefined>(`${base(number)}/attachments/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

/** Имя файла формы по умолчанию (apiFetch не отдаёт заголовок Content-Disposition). */
export const getQaFormFileName = (number: string): string => `${number} Вопросы и ответы.xlsx`;

/** Полная форма для заказчика (xlsx): все вопросы с ответами, без побочных эффектов. */
export function fetchQaFormBlob(number: string): Promise<Blob> {
  return apiFetch<Blob>(`${base(number)}/form`, {
    asBlob: true,
    timeoutMs: FILE_TIMEOUT_MS,
  });
}
