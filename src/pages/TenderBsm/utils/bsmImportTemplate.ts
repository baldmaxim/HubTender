// Шаблон импорта БСМ: пустой лист «БСМ» с заголовками и справочный лист «Затраты».

import * as XLSX from 'xlsx-js-style';
import { writeSheetWithFrozenHeader } from '../../../utils/excel/sheetWriter';
import { BSM_SECTIONS, resolveBsmSection } from './bsmSections';
import type { IBsmCostDetail } from './resolveBsmCost';

const SHEET_NAME = 'БСМ';
const COSTS_SHEET_NAME = 'Затраты';
const FILE_NAME = 'Шаблон импорта БСМ.xlsx';
const HEADERS = ['Наименование', 'Ед. изм.', 'Цена', 'Затрата на строительство', 'Ссылка на КП'];
const COLUMN_WIDTHS = [66.64, 12.64, 18.64, 66.64, 59.64];
const COSTS_HEADERS = ['Затрата на строительство', 'Раздел БСМ'];
const COSTS_WIDTHS = [90.64, 30.64];

const THIN = { style: 'thin', color: { rgb: 'FF000000' } } as const;
const BORDER = { top: THIN, bottom: THIN, left: THIN, right: THIN };
const FONT = { name: 'Times New Roman', sz: 11 };

const makeStyle = (bold: boolean) => ({
  font: { ...FONT, bold },
  alignment: { horizontal: bold ? 'center' : 'left', vertical: 'center', wrapText: true },
  border: BORDER,
});

const buildSheet = (rows: string[][], widths: number[]): XLSX.WorkSheet => {
  const ws: XLSX.WorkSheet = {};
  rows.forEach((row, r) => {
    row.forEach((value, c) => {
      ws[XLSX.utils.encode_cell({ r, c })] = { t: 's', v: value, s: makeStyle(r === 0) };
    });
  });
  ws['!ref'] = XLSX.utils.encode_range({ s: { r: 0, c: 0 }, e: { r: rows.length - 1, c: widths.length - 1 } });
  ws['!cols'] = widths.map((wch) => ({ wch }));
  return ws;
};

/** Разные пары «Категория / Детализация» в порядке справочника и их раздел БСМ. */
const buildCostRows = (details: readonly IBsmCostDetail[]): string[][] => {
  const pairs = new Map<string, string>();
  details.forEach((d) => {
    const pair = [d.categoryName, d.name].filter(Boolean).join(' / ');
    if (pairs.has(pair)) return;
    const code = resolveBsmSection(d.categoryName, d.name);
    pairs.set(pair, BSM_SECTIONS.find((s) => s.code === code)?.title ?? '');
  });
  return Array.from(pairs);
};

/** Книга шаблона (без записи на диск). */
export const buildBsmImportTemplate = (details: readonly IBsmCostDetail[]): XLSX.WorkBook => {
  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, buildSheet([HEADERS], COLUMN_WIDTHS), SHEET_NAME);
  XLSX.utils.book_append_sheet(wb, buildSheet([COSTS_HEADERS, ...buildCostRows(details)], COSTS_WIDTHS), COSTS_SHEET_NAME);
  return wb;
};

export const downloadBsmImportTemplate = (details: readonly IBsmCostDetail[]): void =>
  writeSheetWithFrozenHeader(buildBsmImportTemplate(details), SHEET_NAME, FILE_NAME);
