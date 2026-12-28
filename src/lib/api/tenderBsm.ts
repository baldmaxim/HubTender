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
  /** Файл КП портала, выбранный для строки; null — не выбран. */
  kp_file_id: string | null;
  kp_file_name: string | null;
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
  /** Файл КП портала; null снимает привязку, отсутствие — не менять. */
  kp_file_id?: string | null;
  /** Затрата (детализация); null снимает, отсутствие — не менять. */
  detail_cost_category_id?: string | null;
}

export interface ITenderBsmRefreshResult {
  items: ITenderBsmItem[];
  /** Новые группы расчёта, добавленные строками. */
  added: number;
  /** Строки, у которых изменились количество или число позиций. */
  updated: number;
  /** Строки, выпавшие из расчёта (количество обнулено). */
  obsolete: number;
  /** Новые группы, пропущенные как дубли (то же наименование и цена, что уже есть в БСМ). */
  duplicates: number;
  /** Существующие строки без ссылки, получившие ссылку на КП из расчёта. */
  links_filled?: number;
}

/** Затрата, из которой подтягивать расчёт: категория или детализация (детализация главнее). */
export interface ITenderBsmRefreshScope {
  cost_category_id?: string;
  detail_cost_category_id?: string;
}

/** Порог: из расчёта добавляются только группы с суммой (кол-во × цена) больше этой, ₽. */
export const TENDER_BSM_MIN_GROUP_SUM = 1_000_000;

/** Строка из Excel. Пустые unit_code / quote_link — «нет данных», существующее не затирают. */
export interface ITenderBsmImportRow {
  name: string;
  unit_code: string;
  price_per_unit: number;
  quote_link: string;
  /**
   * Затрата из файла: подходящие детализации в порядке предпочтения (локация не указана — все).
   * Нет поля — затраты в файле нет.
   */
  detail_cost_category_ids?: string[];
}

export interface ITenderBsmImportPayload {
  rows: ITenderBsmImportRow[];
  /** Затрата для новых строк, у которых нет своей; пусто — без затраты. */
  detail_cost_category_id?: string;
}

export interface ITenderBsmImportResult {
  items: ITenderBsmItem[];
  /** Новые строки (наименования не нашлось в БСМ). */
  added: number;
  /** Строки БСМ, где изменились цена, ед. изм., ссылка или затрата. */
  updated: number;
  /** Совпало по наименованию, но значения те же. */
  unchanged: number;
  /** Не добавлены: новое наименование без ед. изм. */
  skipped: number;
  /** Повторы строк в файле (наименование и затрата; учтена первая). */
  duplicates: number;
}

const LONG_TIMEOUT_MS = 60_000;

const bsmPath = (tenderId: string): string =>
  `/api/v1/tenders/${encodeURIComponent(tenderId)}/bsm`;

/** Строки БСМ (изначально пусто — заполняется «Обновить из расчёта» и импортом). */
export const fetchTenderBsm = async (tenderId: string): Promise<ITenderBsmItem[]> => {
  const res = await apiFetch<{ data: { items: ITenderBsmItem[] } }>(bsmPath(tenderId), {
    timeoutMs: LONG_TIMEOUT_MS,
  });
  return res.data?.items ?? [];
};

/**
 * Подтягивает материалы расчёта выбранной затраты: новые — только с суммой
 * больше TENDER_BSM_MIN_GROUP_SUM; у добавленных освежает количество; правки не трогает.
 */
export const refreshTenderBsm = async (
  tenderId: string,
  scope: ITenderBsmRefreshScope,
): Promise<ITenderBsmRefreshResult> => {
  const res = await apiFetch<{ data: ITenderBsmRefreshResult }>(`${bsmPath(tenderId)}/refresh`, {
    method: 'POST',
    body: JSON.stringify(scope),
    timeoutMs: LONG_TIMEOUT_MS,
  });
  return res.data;
};

/** Импорт из Excel: совпавшие по наименованию обновляются, новые добавляются. */
export const importTenderBsm = async (
  tenderId: string,
  payload: ITenderBsmImportPayload,
): Promise<ITenderBsmImportResult> => {
  const res = await apiFetch<{ data: ITenderBsmImportResult }>(`${bsmPath(tenderId)}/import`, {
    method: 'POST',
    body: JSON.stringify(payload),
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

export interface ITenderBsmKpLink {
  kp_file_id: string;
  url: string;
  expires_at: string;
}

/** Какому файлу КП соответствует портальная ссылка из колонки «Ссылка на КП» (текст после trim). */
export interface ITenderBsmKpQuoteLink {
  quote_link: string;
  kp_file_id: string;
}

export interface ITenderBsmKpLinks {
  links: ITenderBsmKpLink[];
  quote_links: ITenderBsmKpQuoteLink[];
}

/**
 * Новые внешние ссылки на 3 месяца на файлы КП портала: привязанные к строкам БСМ и
 * найденные по портальным ссылкам из колонки «Ссылка на КП».
 */
export const createTenderBsmKpLinks = async (tenderId: string): Promise<ITenderBsmKpLinks> => {
  // Старый бэкенд не отдаёт quote_links.
  type Body = { links?: ITenderBsmKpLink[]; quote_links?: ITenderBsmKpQuoteLink[] };
  const res = await apiFetch<Body | { data: Body }>(`${bsmPath(tenderId)}/kp-links`, {
    method: 'POST',
    timeoutMs: LONG_TIMEOUT_MS,
  });
  const body = 'data' in res ? res.data : res;
  return { links: body.links ?? [], quote_links: body.quote_links ?? [] };
};

/** Удаляет строки (мягко); возвращает число удалённых. */
export const deleteTenderBsmItems = async (tenderId: string, ids: string[]): Promise<number> => {
  const res = await apiFetch<{ data: { deleted: number } }>(`${bsmPath(tenderId)}/items/delete`, {
    method: 'POST',
    body: JSON.stringify({ ids }),
  });
  return res.data?.deleted ?? 0;
};
