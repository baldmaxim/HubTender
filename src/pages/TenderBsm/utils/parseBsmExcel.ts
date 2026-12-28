import * as XLSX from 'xlsx';
import type { ITenderBsmImportRow } from '../../../lib/api/tenderBsm';

export interface IBsmSkippedRow {
  /** Номер строки в Excel (с 1). */
  row: number;
  reason: string;
}

/** Строка файла: поля контракта импорта (без затраты), номер строки Excel и текст затраты. */
export interface IParsedBsmRow extends ITenderBsmImportRow {
  excelRow: number;
  /** Пусто — затраты у строки нет. */
  costText: string;
}

export interface IParsedBsmExcel {
  sheetName: string;
  rows: IParsedBsmRow[];
  /** В файле есть колонка затраты. */
  hasCostColumn: boolean;
  /** Строки, не попавшие в импорт по причине, о которой стоит сказать пользователю. */
  skipped: IBsmSkippedRow[];
}

const SHEET_NAME = 'БСМ';
const HEADER_SCAN_ROWS = 30;
const HEADER_ERROR =
  'Не найдена строка заголовков: Наименование, Ед. изм., Цена, Затрата на строительство, Ссылка на КП';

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
  /** Колонки затраты: пусто, одна или две (категория, детализация). */
  cost: number[];
}

/** Колонки затраты по заголовку; цены, стоимости и ссылки затратой не считаются. */
const findCostColumns = (cells: string[]): number[] => {
  const usable = cells.map((c) => (/цена|стоимост|ссылк/.test(c) ? '' : c));
  const isDetail = (c: string): boolean => c.includes('детализ') && !c.includes('категор');
  const isCategory = (c: string): boolean => c.includes('категор') && !c.includes('детализ');
  const category = usable.findIndex(isCategory);
  const detail = usable.findIndex(isDetail);
  if (category !== -1 && detail !== -1) return [category, detail];
  const combined = usable.findIndex((c) => c.includes('затрат') || (c.includes('категор') && c.includes('детализ')));
  const single = [combined, detail, category].find((i) => i !== -1);
  return single === undefined ? [] : [single];
};

const findColumns = (grid: unknown[][]): IColumns | null => {
  const limit = Math.min(grid.length, HEADER_SCAN_ROWS);
  for (let r = 0; r < limit; r += 1) {
    const cells = grid[r].map(normalize);
    let cost = findCostColumns(cells);
    let name = cells.findIndex((c, i) => !cost.includes(i) && c.includes('наименован'));
    if (name === -1) {
      // Единственная колонка наименования («Наименование работ и затрат») — не затрата.
      name = cells.findIndex((c) => c.includes('наименован'));
      if (name !== -1) cost = findCostColumns(cells.map((c, i) => (i === name ? '' : c)));
    }
    const price = cells.findIndex((c, i) => i !== name && !cost.includes(i) && c.includes('цена'));
    if (name === -1 || price === -1) continue;
    const used = new Set([name, price, ...cost]);
    let unit = cells.findIndex((c, i) => !used.has(i) && c.includes('ед') && c.includes('изм'));
    if (unit === -1) unit = cells.findIndex((c, i) => !used.has(i) && c.includes('единиц'));
    if (unit !== -1) used.add(unit);
    let link = cells.findIndex((c, i) => !used.has(i) && c.includes('ссылк'));
    if (link === -1) link = cells.findIndex((c, i) => !used.has(i) && /(^|[^а-я])кп([^а-я]|$)/.test(c));
    return { headerRow: r, name, price, unit, link, cost };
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

  const rows: IParsedBsmRow[] = [];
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
      excelRow,
      // Две колонки дают «категория / детализация»; пустая часть не склеивается.
      costText: columns.cost.map((col) => text(line[col])).filter(Boolean).join(' / '),
    });
  }
  return { sheetName, rows, skipped, hasCostColumn: columns.cost.length > 0 };
};
