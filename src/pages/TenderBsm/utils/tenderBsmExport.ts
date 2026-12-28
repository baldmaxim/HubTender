// Экспорт страницы «БСМ» тендера в Excel по образцу заказчика
// «Приложение №5. Базовая стоимость материалов».

import * as XLSX from 'xlsx-js-style';
import type { ITenderBsmItem } from '../../../lib/api/tenderBsm';
import { writeSheetWithFrozenHeader } from '../../../utils/excel/sheetWriter';
import {
  BSM_ENGINEERING_TITLE,
  BSM_SECTIONS,
  normalizeBsmText,
  resolveBsmSection,
  type BsmSectionCode,
} from './bsmSections';

export interface ITenderBsmExportMeta {
  tenderTitle: string;
  tenderNumber: string;
  version: number | null;
  /** Ссылки КП портала: kp_file_id → url. Строки с kp_file_id получают их вместо quote_link. */
  kpUrls?: ReadonlyMap<string, string>;
  /** Портальные ссылки из колонки «Ссылка на КП»: quote_link после trim → url на тот же файл. */
  quoteUrls?: ReadonlyMap<string, string>;
  /** Минимальный срок действия ссылок портала (ISO); задан — в примечании пишется «действительны до». Передавать только если ссылки портала использованы. */
  kpExpiresAt?: string | null;
}

export type TenderBsmExportRow =
  | { kind: 'section'; level: 1 | 2; number: string; title: string }
  | { kind: 'item'; number: string; name: string; unit: string; price: number; links: string[] };

const SHEET_NAME = 'БСМ';
const FIRST_COL = 1; // B
const LAST_COL = 6; // G
const HEADER_ROWS = 5;
const FILL_LEVEL_1 = 'FFB4C6E7';
const FILL_LEVEL_2 = 'FFD9E2F3';
const PRICE_FORMAT = '#,##0.00';
const MAX_FILE_NAME = 150; // вместе с расширением
const FILE_EXT = '.xlsx';

const HEADERS = [
  '№ п/п',
  'Наименование материала',
  'Ед. изм.',
  'Цена, руб., с доставкой и НДС/ед. изм.',
  'Валюта',
  'Ссылка на КП',
];
const COLUMN_WIDTHS = [9.21, 20.64, 66.64, 20.64, 25.21, 20.64, 59.64];

const textOf = (value: string | null): string => value ?? '';
const compareText = (a: string, b: string): number => a.localeCompare(b, 'ru');

const compareItems = (a: ITenderBsmItem, b: ITenderBsmItem): number => {
  const ao = a.category_order ?? Number.POSITIVE_INFINITY;
  const bo = b.category_order ?? Number.POSITIVE_INFINITY;
  if (ao !== bo) return ao < bo ? -1 : 1;
  return (
    compareText(textOf(a.cost_category_name), textOf(b.cost_category_name)) ||
    compareText(textOf(a.detail_cost_category_name), textOf(b.detail_cost_category_name)) ||
    compareText(textOf(a.location), textOf(b.location)) ||
    compareText(a.name, b.name)
  );
};

interface IMergedItem {
  name: string;
  unit: string;
  price: number;
  links: string[];
  /** Ссылки портала: если есть, заменяют ссылки на КП из quote_link. */
  portalLinks: string[];
}

/** Слияние дублей в разделе: имя + ед. изм. + цена (в копейках); ссылки — уникальные. */
const mergeDuplicates = (
  items: ITenderBsmItem[],
  kpUrls?: ReadonlyMap<string, string>,
  quoteUrls?: ReadonlyMap<string, string>,
): IMergedItem[] => {
  const byKey = new Map<string, IMergedItem>();
  for (const item of items) {
    const key = `${normalizeBsmText(item.name)}|${normalizeBsmText(item.unit_code)}|${Math.round(item.price_per_unit * 100)}`;
    let merged = byKey.get(key);
    if (!merged) {
      merged = { name: item.name, unit: item.unit_code, price: item.price_per_unit, links: [], portalLinks: [] };
      byKey.set(key, merged);
    }
    const link = (item.quote_link ?? '').trim();
    const portalUrl = (item.kp_file_id ? kpUrls?.get(item.kp_file_id) : undefined) ?? quoteUrls?.get(link);
    if (portalUrl && !merged.portalLinks.includes(portalUrl)) merged.portalLinks.push(portalUrl);
    if (link && !merged.links.includes(link)) merged.links.push(link);
  }
  return [...byKey.values()];
};

/** Строки выгрузки: заголовки разделов и материалы с нумерацией. Пустые разделы пропускаются. */
export const buildTenderBsmExportRows = (
  items: ITenderBsmItem[],
  kpUrls?: ReadonlyMap<string, string>,
  quoteUrls?: ReadonlyMap<string, string>,
): TenderBsmExportRow[] => {
  const bySection = new Map<BsmSectionCode, ITenderBsmItem[]>();
  for (const item of items) {
    const code = resolveBsmSection(item.cost_category_name, item.detail_cost_category_name);
    const list = bySection.get(code);
    if (list) list.push(item);
    else bySection.set(code, [item]);
  }

  const rows: TenderBsmExportRow[] = [];
  let engineeringShown = false;
  for (const section of BSM_SECTIONS) {
    const sectionItems = bySection.get(section.code);
    if (!sectionItems || sectionItems.length === 0) continue;
    const isSub = section.code.startsWith('5.');
    if (isSub && !engineeringShown) {
      rows.push({ kind: 'section', level: 1, number: '5', title: BSM_ENGINEERING_TITLE });
      engineeringShown = true;
    }
    rows.push({ kind: 'section', level: isSub ? 2 : 1, number: section.code, title: section.title });
    const merged = mergeDuplicates([...sectionItems].sort(compareItems), kpUrls, quoteUrls);
    merged.forEach((m, i) => {
      rows.push({
        kind: 'item',
        number: `${section.code}.${i + 1}`,
        name: m.name,
        unit: m.unit,
        price: m.price,
        links: m.portalLinks.length > 0 ? m.portalLinks : m.links,
      });
    });
  }
  return rows;
};

// ---- Оформление -----------------------------------------------------------

const THIN = { style: 'thin', color: { rgb: 'FF000000' } } as const;
const BORDER = { top: THIN, bottom: THIN, left: THIN, right: THIN };
const FONT = { name: 'Times New Roman', sz: 11 };

interface ICellStyleOptions {
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  horizontal: 'center' | 'left';
  wrap?: boolean;
  fill?: string;
}

const makeStyle = ({ bold, italic, underline, horizontal, wrap, fill }: ICellStyleOptions) => ({
  font: { ...FONT, bold: !!bold, italic: !!italic, underline: !!underline },
  alignment: { horizontal, vertical: 'center', wrapText: !!wrap },
  border: BORDER,
  ...(fill ? { fill: { patternType: 'solid', fgColor: { rgb: fill } } } : {}),
});

const putCell = (
  ws: XLSX.WorkSheet,
  r: number,
  c: number,
  cell: XLSX.CellObject,
): void => {
  ws[XLSX.utils.encode_cell({ r, c })] = cell;
};

const writeTitleAndHeader = (ws: XLSX.WorkSheet): void => {
  const titleStyle = makeStyle({ bold: true, italic: true, horizontal: 'center', wrap: true });
  for (let r = 1; r <= 2; r++) {
    for (let c = FIRST_COL; c <= LAST_COL; c++) {
      const isOrigin = r === 1 && c === FIRST_COL;
      putCell(ws, r, c, {
        t: 's',
        v: isOrigin ? 'БАЗОВАЯ СТОИМОСТЬ РЕСУРСОВ (МАТЕРИАЛОВ)' : '',
        s: titleStyle,
      });
    }
  }
  const headerStyle = makeStyle({ bold: true, horizontal: 'center', wrap: true });
  HEADERS.forEach((text, i) => {
    putCell(ws, 3, FIRST_COL + i, { t: 's', v: text, s: headerStyle });
    putCell(ws, 4, FIRST_COL + i, { t: 'n', v: i + 1, s: headerStyle });
  });
};

const writeSectionRow = (ws: XLSX.WorkSheet, r: number, row: Extract<TenderBsmExportRow, { kind: 'section' }>): void => {
  const fill = row.level === 1 ? FILL_LEVEL_1 : FILL_LEVEL_2;
  putCell(ws, r, 1, { t: 's', v: row.number, z: '@', s: makeStyle({ horizontal: 'center', fill }) });
  putCell(ws, r, 2, { t: 's', v: row.title, s: makeStyle({ bold: true, horizontal: 'left', wrap: true, fill }) });
  for (let c = 3; c <= LAST_COL; c++) {
    putCell(ws, r, c, { t: 's', v: '', s: makeStyle({ horizontal: 'center', fill }) });
  }
};

const writeItemRow = (ws: XLSX.WorkSheet, r: number, row: Extract<TenderBsmExportRow, { kind: 'item' }>): void => {
  // Стиль создаётся для каждой ячейки заново: библиотека дописывает в объект стиля numFmt из z.
  const center = () => makeStyle({ horizontal: 'center', wrap: true });
  putCell(ws, r, 1, { t: 's', v: row.number, z: '@', s: center() });
  putCell(ws, r, 2, { t: 's', v: row.name, s: makeStyle({ horizontal: 'left', wrap: true }) });
  putCell(ws, r, 3, { t: 's', v: row.unit, s: center() });
  putCell(ws, r, 4, { t: 'n', v: row.price, z: PRICE_FORMAT, s: center() });
  putCell(ws, r, 5, { t: 's', v: 'RUB', s: center() });
  const linkStyle = makeStyle({ horizontal: 'center', wrap: true, underline: true });
  const linkCell: XLSX.CellObject = { t: 's', v: row.links.join('; '), s: linkStyle };
  if (/^https?:\/\//i.test(row.links[0] ?? '')) linkCell.l = { Target: row.links[0] };
  putCell(ws, r, 6, linkCell);
};

/** ДД.ММ.ГГГГ; null, если дата не разобралась. */
const formatExpiry = (iso: string): string | null => {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? null : date.toLocaleDateString('ru-RU');
};

const writeNotes = (ws: XLSX.WorkSheet, lastRow: number, kpExpiresAt?: string | null): void => {
  const base = { alignment: { horizontal: 'left', vertical: 'center' } };
  // Две пустые строки после материалов, затем примечание без рамок.
  putCell(ws, lastRow + 2, 2, {
    t: 's',
    v: 'Примечание',
    s: { ...base, font: { ...FONT, bold: true, color: { rgb: 'FF000000' } } },
  });
  putCell(ws, lastRow + 3, 2, {
    t: 's',
    v: 'Материал с Доставкой и НДС',
    s: { ...base, font: { ...FONT, color: { rgb: 'FFFF0000' } } },
  });
  const expiry = kpExpiresAt ? formatExpiry(kpExpiresAt) : null;
  if (!expiry) return;
  putCell(ws, lastRow + 4, 2, {
    t: 's',
    v: `Ссылки на КП действительны до ${expiry}`,
    s: { ...base, font: { ...FONT, color: { rgb: 'FFFF0000' } } },
  });
};

/** Книга Excel с листом «БСМ» (без записи на диск). */
export const buildTenderBsmWorkbook = (
  items: ITenderBsmItem[],
  meta: ITenderBsmExportMeta,
): XLSX.WorkBook => {
  const rows = buildTenderBsmExportRows(items, meta.kpUrls, meta.quoteUrls);
  const ws: XLSX.WorkSheet = {};
  writeTitleAndHeader(ws);

  let r = HEADER_ROWS; // 0-based индекс первой строки данных (строка 6)
  for (const row of rows) {
    if (row.kind === 'section') writeSectionRow(ws, r, row);
    else writeItemRow(ws, r, row);
    r++;
  }
  const lastRow = r - 1;
  writeNotes(ws, lastRow, meta.kpExpiresAt);

  ws['!ref'] = XLSX.utils.encode_range({ s: { r: 0, c: 0 }, e: { r: lastRow + (meta.kpExpiresAt ? 4 : 3), c: LAST_COL } });
  ws['!cols'] = COLUMN_WIDTHS.map((wch) => ({ wch }));
  ws['!merges'] = [{ s: { r: 1, c: FIRST_COL }, e: { r: 2, c: LAST_COL } }];
  ws['!autofilter'] = { ref: `B4:G${lastRow + 1}` };
  ws['!margins'] = { left: 0.7, right: 0.7, top: 0.75, bottom: 0.75, header: 0.3, footer: 0.3 };

  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, ws, SHEET_NAME);
  return wb;
};

/** Имя файла: БСМ_{номер}_{название}_v{версия}.xlsx без недопустимых символов, ≤150. */
export const buildTenderBsmFileName = (meta: ITenderBsmExportMeta): string => {
  const version = meta.version === null ? '' : `_v${meta.version}`;
  const base = `БСМ_${meta.tenderNumber}_${meta.tenderTitle}${version}`
    .replace(/[\\/?%*:|"<>]/g, '_')
    .slice(0, MAX_FILE_NAME - FILE_EXT.length);
  return `${base}${FILE_EXT}`;
};

/** Выгружает все строки БСМ в Excel; false — выгружать нечего. */
export const exportTenderBsmToExcel = (items: ITenderBsmItem[], meta: ITenderBsmExportMeta): boolean => {
  if (items.length === 0) return false;
  const wb = buildTenderBsmWorkbook(items, meta);
  writeSheetWithFrozenHeader(wb, SHEET_NAME, buildTenderBsmFileName(meta), HEADER_ROWS);
  return true;
};
