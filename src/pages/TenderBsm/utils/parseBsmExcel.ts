import * as XLSX from 'xlsx';
import type { ITenderBsmImportRow } from '../../../lib/api/tenderBsm';

export interface IBsmSkippedRow {
  /** Номер строки в Excel (с 1). */
  row: number;
  reason: string;
}

export interface IParsedBsmExcel {
  sheetName: string;
  rows: ITenderBsmImportRow[];
  /** Строки, не попавшие в импорт по причине, о которой стоит сказать пользователю. */
  skipped: IBsmSkippedRow[];
}

const SHEET_NAME = 'БСМ';
const HEADER_SCAN_ROWS = 30;
const HEADER_ERROR = 'Не найдена строка заголовков: Наименование, Ед. изм., Цена, Ссылка на КП';

const normalize = (value: unknown): string =>
  String(value ?? '')
    .toLowerCase()
    .replace(/ё/g, 'е')
    .trim();

const text = (value: unknown): string => String(value ?? '').trim();

const isBlank = (value: unknown): boolean => text(value) === '';

interface IColumns {
  headerRow: number;
  name: number;
  price: number;
  unit: number;
  link: number;
}

const findColumns = (grid: unknown[][]): IColumns | null => {
  const limit = Math.min(grid.length, HEADER_SCAN_ROWS);
  for (let r = 0; r < limit; r += 1) {
    const cells = grid[r].map(normalize);
    const name = cells.findIndex((c) => c.includes('наименован'));
    const price = cells.findIndex((c, i) => i !== name && c.includes('цена'));
    if (name === -1 || price === -1) continue;
    const used = new Set([name, price]);
    let unit = cells.findIndex((c, i) => !used.has(i) && c.includes('ед') && c.includes('изм'));
    if (unit === -1) unit = cells.findIndex((c, i) => !used.has(i) && c.includes('единиц'));
    if (unit !== -1) used.add(unit);
    let link = cells.findIndex((c, i) => !used.has(i) && c.includes('ссылк'));
    if (link === -1) link = cells.findIndex((c, i) => !used.has(i) && /(^|[^а-я])кп([^а-я]|$)/.test(c));
    return { headerRow: r, name, price, unit, link };
  }
  return null;
};

/** Цена из ячейки: число как есть; текст — без пробелов, «,» → «.», хвост («₽», «руб») отброшен. null — не разобрана. */
const parsePrice = (value: unknown): number | null => {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  const cleaned = String(value ?? '').replace(/\s/g, '').replace(',', '.');
  const match = /^(-?\d+(?:\.\d+)?)[^\d.,-]*$/.exec(cleaned);
  if (!match) return null;
  const parsed = parseFloat(match[1]);
  return Number.isFinite(parsed) ? parsed : null;
};

/**
 * Разбирает Excel с материалами: лист «БСМ» (иначе первый), заголовки ищутся в первых 30 строках.
 * Бросает Error с текстом для пользователя, если файл не распознан.
 */
export const parseBsmExcel = (data: ArrayBuffer): IParsedBsmExcel => {
  let workbook: XLSX.WorkBook;
  try {
    workbook = XLSX.read(data, { type: 'array' });
  } catch {
    throw new Error('Не удалось прочитать файл Excel');
  }
  const sheetName = workbook.SheetNames.includes(SHEET_NAME) ? SHEET_NAME : workbook.SheetNames[0];
  const sheet = sheetName ? workbook.Sheets[sheetName] : undefined;
  if (!sheet || !sheet['!ref']) throw new Error(HEADER_ERROR);

  const range = XLSX.utils.decode_range(sheet['!ref']);
  const grid = XLSX.utils.sheet_to_json<unknown[]>(sheet, { header: 1, raw: true, defval: '' });
  const columns = findColumns(grid);
  if (!columns) throw new Error(HEADER_ERROR);

  const linkOf = (gridRow: number, col: number, cell: unknown): string => {
    const address = XLSX.utils.encode_cell({ r: gridRow + range.s.r, c: col + range.s.c });
    const target = sheet[address]?.l?.Target;
    return (typeof target === 'string' && target.trim()) || text(cell);
  };

  const rows: ITenderBsmImportRow[] = [];
  const skipped: IBsmSkippedRow[] = [];
  for (let r = columns.headerRow + 1; r < grid.length; r += 1) {
    const line = grid[r];
    const excelRow = r + range.s.r + 1;
    const name = text(line[columns.name]);
    const priceCell = line[columns.price];
    const unitCell = columns.unit === -1 ? '' : line[columns.unit];
    const noPriceAndUnit = isBlank(priceCell) && isBlank(unitCell);

    if (name === '') {
      if (!noPriceAndUnit) skipped.push({ row: excelRow, reason: 'нет наименования' });
      continue;
    }
    // Нумерация колонок («1 2 3 4 5 6»), заголовки разделов и примечания — не материалы.
    if (!/\p{L}/u.test(name) || noPriceAndUnit) continue;

    const price = parsePrice(priceCell);
    if (price === null) {
      skipped.push({
        row: excelRow,
        reason: isBlank(priceCell) ? 'нет цены' : `неверная цена «${text(priceCell)}»`,
      });
      continue;
    }
    if (price < 0) {
      skipped.push({ row: excelRow, reason: `отрицательная цена «${text(priceCell)}»` });
      continue;
    }
    rows.push({
      name,
      unit_code: text(unitCell),
      price_per_unit: price,
      quote_link: columns.link === -1 ? '' : linkOf(r, columns.link, line[columns.link]),
    });
  }
  return { sheetName, rows, skipped };
};
