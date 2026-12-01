// БСМ (базовая стоимость материалов) по тендеру — страница /tender-bsm.
// Go BFF: /api/v1/tenders/:id/bsm*. Строки — снимок материалов расчёта
// (посев на сервере при первом открытии) плюс правки пользователя.

import { apiFetch } from './client';

export type TenderBsmMaterialType = 'основн.' | 'вспомогат.';

export interface ITenderBsmItem {
  id: string;
  tender_id: string;
  /** true — строка добавлена вручную; false — посеяна из расчёта. */
  is_manual: boolean;
  material_name_id: string | null;
  detail_cost_category_id: string | null;
  cost_category_name: string | null;
  detail_cost_category_name: string | null;
  location: string | null;
  /** detail_cost_categories.order_num — порядок затраты. */
  category_order: number | null;
  material_type: TenderBsmMaterialType | null;
  name: string;
  unit_code: string;
  /** Количество из расчёта (с коэффициентом расхода); null у ручных строк. */
  quantity: number | null;
  /** Цена за ед., ₽: цена из расчёта + доставка; редактируется. */
  price_per_unit: number;
  quote_link: string | null;
  /** Строк расчёта в группе; 0 у ручных и у выпавших из расчёта. */
  usage_count: number;
  created_at: string;
  updated_at: string;
}

export interface ITenderBsmCreatePayload {
  name: string;
  unit_code: string;
  price_per_unit: number;
  /** Пустая строка или отсутствие — без ссылки. */
  quote_link?: string;
  /** Пустая строка или отсутствие — без затраты. */
  detail_cost_category_id?: string;
}

export interface ITenderBsmUpdatePayload {
  name?: string;
  unit_code?: string;
  price_per_unit?: number;
  /** Пустая строка очищает ссылку. */
  quote_link?: string;
}

export interface ITenderBsmRefreshResult {
  items: ITenderBsmItem[];
  /** Новые группы расчёта, добавленные строками. */
  added: number;
  /** Строки, у которых изменились количество или число позиций. */
  updated: number;
  /** Строки, выпавшие из расчёта (количество обнулено). */
  obsolete: number;
}

const LONG_TIMEOUT_MS = 60_000;

const bsmPath = (tenderId: string): string =>
  `/api/v1/tenders/${encodeURIComponent(tenderId)}/bsm`;

/** Строки БСМ; при первом открытии сервер заполняет их из расчёта. */
export const fetchTenderBsm = async (tenderId: string): Promise<ITenderBsmItem[]> => {
  const res = await apiFetch<{ data: { items: ITenderBsmItem[] } }>(bsmPath(tenderId), {
    timeoutMs: LONG_TIMEOUT_MS,
  });
  return res.data?.items ?? [];
};

/** Добавляет новые материалы расчёта, освежает количество; правки не трогает. */
export const refreshTenderBsm = async (tenderId: string): Promise<ITenderBsmRefreshResult> => {
  const res = await apiFetch<{ data: ITenderBsmRefreshResult }>(`${bsmPath(tenderId)}/refresh`, {
    method: 'POST',
    timeoutMs: LONG_TIMEOUT_MS,
  });
  return res.data;
};

export const createTenderBsmItem = async (
  tenderId: string,
  payload: ITenderBsmCreatePayload,
): Promise<ITenderBsmItem> => {
  const res = await apiFetch<{ data: ITenderBsmItem }>(`${bsmPath(tenderId)}/items`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
};

export const updateTenderBsmItem = async (
  tenderId: string,
  itemId: string,
  payload: ITenderBsmUpdatePayload,
): Promise<ITenderBsmItem> => {
  const res = await apiFetch<{ data: ITenderBsmItem }>(
    `${bsmPath(tenderId)}/items/${encodeURIComponent(itemId)}`,
    { method: 'PATCH', body: JSON.stringify(payload) },
  );
  return res.data;
};

/** Удаляет строки (мягко); возвращает число удалённых. */
export const deleteTenderBsmItems = async (tenderId: string, ids: string[]): Promise<number> => {
  const res = await apiFetch<{ data: { deleted: number } }>(`${bsmPath(tenderId)}/items/delete`, {
    method: 'POST',
    body: JSON.stringify({ ids }),
  });
  return res.data?.deleted ?? 0;
};
