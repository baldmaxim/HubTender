import type { ITenderBsmItem } from '../../lib/api/tenderBsm';
import type { ICostOption } from './hooks/useTenderBsm';

/** Значение фильтра затраты для строк без затраты. */
export const EXPENSE_NONE = '__none__';

/**
 * Подпись затраты строки: «Категория / Детализация / Локализация» или '—'.
 * withCategory=false — без префикса категории (когда категория уже выбрана фильтром).
 */
export const getItemCostLabel = (
  item: Pick<ITenderBsmItem, 'cost_category_name' | 'detail_cost_category_name' | 'location'>,
  withCategory = true,
): string =>
  [withCategory ? item.cost_category_name : null, item.detail_cost_category_name, item.location]
    .filter(Boolean)
    .join(' / ') || '—';

/** Список затрат с подписью текущей затраты строки, даже если справочник ещё не загружен (иначе виден UUID). */
export const withCurrentCostOption = (
  options: ICostOption[],
  item: Pick<ITenderBsmItem, 'detail_cost_category_id' | 'cost_category_name' | 'detail_cost_category_name' | 'location'>,
): ICostOption[] => {
  const id = item.detail_cost_category_id;
  if (!id || options.some((option) => option.value === id)) return options;
  return [...options, { value: id, label: getItemCostLabel(item) }];
};

/** Сумма строки, ₽ (округлена); null, если количества нет (ручная строка). */
export const getItemSum = (item: Pick<ITenderBsmItem, 'quantity' | 'price_per_unit'>): number | null =>
  item.quantity === null ? null : Math.round(item.quantity * item.price_per_unit);

/** Похожа на ссылку портала на КП: последний сегмент пути — 12 символов [0-9A-Za-z]. */
export const isPortalKpLink = (value: string | null | undefined): boolean => {
  const path = (value ?? '')
    .trim()
    .split(/[?#]/)[0]
    .replace(/^[a-z][a-z\d+.-]*:\/\/[^/]*/i, '');
  return /\/[0-9A-Za-z]{12}\/?$/.test(path);
};

export const isHttpUrl = (value: string | null | undefined): boolean => /^https?:\/\//i.test((value ?? '').trim());

/** Формат цены в поле: пробелы между тысячами, запятая-разделитель. Пока вводят — текст как есть. */
export const priceFormatter = (
  value: string | number | undefined,
  info: { userTyping: boolean; input: string },
): string => {
  if (info.userTyping) return info.input;
  if (value === undefined || value === '') return '';
  const [int, frac] = String(value).split('.');
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
  return `${grouped},${(frac ?? '').padEnd(2, '0')}`;
};

export const priceParser = (display: string | undefined): string =>
  (display ?? '').replace(/\s/g, '').replace(',', '.');

/** Порядок строк как на сервере: category_order (null — в конец), затем названия затраты, наименование. */
export const compareBsmItems = (a: ITenderBsmItem, b: ITenderBsmItem): number => {
  if (a.category_order !== b.category_order) {
    if (a.category_order === null) return 1;
    if (b.category_order === null) return -1;
    return a.category_order - b.category_order;
  }
  const keys = ['cost_category_name', 'detail_cost_category_name', 'location', 'name'] as const;
  for (const key of keys) {
    const diff = (a[key] ?? '').localeCompare(b[key] ?? '', 'ru');
    if (diff !== 0) return diff;
  }
  return 0;
};

/** Вставляет строку в отсортированный список на место по порядку сервера. */
export const insertBsmItem = (items: ITenderBsmItem[], added: ITenderBsmItem): ITenderBsmItem[] => {
  const index = items.findIndex((item) => compareBsmItems(added, item) < 0);
  if (index === -1) return [...items, added];
  return [...items.slice(0, index), added, ...items.slice(index)];
};
