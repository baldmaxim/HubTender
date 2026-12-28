// Сопоставление текста затраты из файла импорта со справочником затрат. Без XLSX и React.

import { normalizeBsmText } from './bsmSections';

export interface IBsmCostDetail {
  value: string;
  categoryId: string;
  categoryName: string;
  name: string;
  location: string | null;
}

/** ids — подходящие детализации в порядке справочника; ambiguous — их несколько. */
export interface IBsmCostMatch {
  ids: string[];
  ambiguous: boolean;
}

type CostMap = Map<string, IBsmCostDetail[]>;

export interface IBsmCostIndex {
  full: CostMap;
  pair: CostMap;
  detailLocation: CostMap;
  detail: CostMap;
  category: CostMap;
}

/** Подпись затраты для сравнения целиком: по « / » не режем — слэш есть внутри названий. */
export const normalizeCostLabel = (value: string): string =>
  normalizeBsmText(value)
    .replace(/\s*[/\\|]\s*/g, '/')
    .replace(/[–—]/g, '-')
    .replace(/[/.;\s]+$/, '');

const add = (map: CostMap, parts: (string | null)[], detail: IBsmCostDetail): void => {
  const key = normalizeCostLabel(parts.filter(Boolean).join('/'));
  if (!key) return;
  const list = map.get(key);
  if (list) list.push(detail);
  else map.set(key, [detail]);
};

export const buildBsmCostIndex = (details: readonly IBsmCostDetail[]): IBsmCostIndex => {
  const index: IBsmCostIndex = {
    full: new Map(),
    pair: new Map(),
    detailLocation: new Map(),
    detail: new Map(),
    category: new Map(),
  };
  details.forEach((d) => {
    add(index.full, [d.categoryName, d.name, d.location], d);
    add(index.pair, [d.categoryName, d.name], d);
    add(index.detailLocation, [d.name, d.location], d);
    add(index.detail, [d.name], d);
    add(index.category, [d.categoryName], d);
  });
  return index;
};

const sameCategory = (list: IBsmCostDetail[]): boolean => list.every((d) => d.categoryId === list[0].categoryId);

const sameDetail = (list: IBsmCostDetail[]): boolean =>
  list.every((d) => normalizeCostLabel(d.name) === normalizeCostLabel(list[0].name));

/**
 * null — не найдено в справочнике. Название категории среди детализаций не ищется
 * (у МОКАП есть детализации с такими же именами): берутся все записи категории,
 * если детализация в ней одна, иначе null.
 */
export const resolveBsmCost = (text: string, index: IBsmCostIndex): IBsmCostMatch | null => {
  const key = normalizeCostLabel(text);
  if (!key) return null;
  const byLabel = index.full.get(key) ?? index.pair.get(key);
  const category = index.category.get(key);
  const byName = category
    ? sameDetail(category)
      ? category
      : undefined
    : [index.detailLocation.get(key), index.detail.get(key)].find((list) => list && sameCategory(list));
  const found = byLabel ?? byName;
  if (!found) return null;
  return { ids: found.map((d) => d.value), ambiguous: found.length > 1 };
};

/** Один разный текст затраты из файла. */
export interface IBsmCostText {
  key: string;
  /** Как написано в первой строке с этим текстом. */
  text: string;
  excelRows: number[];
  match: IBsmCostMatch | null;
  /** Совпадения нет, но текст равен названию категории. */
  categoryOnly: boolean;
}

/** Выбор пользователя по ключу текста: нет ключа — не трогал, null — очистил. */
export type BsmCostPicks = Readonly<Record<string, string | null | undefined>>;

export const groupBsmCostTexts = (
  rows: readonly { excelRow: number; costText: string }[],
  index: IBsmCostIndex,
): Map<string, IBsmCostText> => {
  const groups = new Map<string, IBsmCostText>();
  rows.forEach(({ excelRow, costText }) => {
    const key = normalizeCostLabel(costText);
    if (!key) return;
    const group = groups.get(key);
    if (group) {
      group.excelRows.push(excelRow);
      return;
    }
    const match = resolveBsmCost(costText, index);
    const categoryOnly = !match && index.category.has(key);
    groups.set(key, { key, text: costText, excelRows: [excelRow], match, categoryOnly });
  });
  return groups;
};

/** Затраты строк с данным текстом: выбор пользователя, а без него — всё найденное. */
export const getBsmCostIds = (group: IBsmCostText | undefined, picks: BsmCostPicks): string[] => {
  if (!group) return [];
  const picked = picks[group.key];
  if (picked === undefined) return group.match?.ids ?? [];
  return picked ? [picked] : [];
};
