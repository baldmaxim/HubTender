import { FC, useEffect, useMemo, useState } from 'react';
import { Alert, Segmented, Spin } from 'antd';
import type { WorkBook } from 'xlsx';
import styles from './kp.module.css';

export const MAX_SHEET_ROWS = 2000;
export const MAX_SHEET_COLS = 60;

interface IKpSheetPreviewProps {
  blob: Blob;
}

interface ISheetView {
  rows: string[][];
  truncated: boolean;
}

const cellText = (v: unknown): string => (v === null || v === undefined ? '' : String(v));

/** Лист → массив строк с лимитами; хвостовые пустые колонки отбрасываются. */
const buildSheetView = (wb: WorkBook, name: string, xlsx: typeof import('xlsx')): ISheetView => {
  const ws = wb.Sheets[name];
  if (!ws) return { rows: [], truncated: false };
  const raw = xlsx.utils.sheet_to_json<unknown[]>(ws, { header: 1, raw: false, defval: '', blankrows: true });
  const truncatedRows = raw.length > MAX_SHEET_ROWS;
  let cols = 0;
  let truncatedCols = false;
  const rows = raw.slice(0, MAX_SHEET_ROWS).map((r) => {
    const cells = r.map(cellText);
    let last = cells.length;
    while (last > 0 && cells[last - 1] === '') last -= 1;
    if (last > MAX_SHEET_COLS) truncatedCols = true;
    cols = Math.max(cols, Math.min(last, MAX_SHEET_COLS));
    return cells;
  });
  return { rows: rows.map((r) => Array.from({ length: cols }, (_, i) => r[i] ?? '')), truncated: truncatedRows || truncatedCols };
};

/** Таблицы xlsx/xls/csv: лист за листом, без dangerouslySetInnerHTML. SheetJS подгружается при открытии. */
export const KpSheetPreview: FC<IKpSheetPreviewProps> = ({ blob }) => {
  const [book, setBook] = useState<{ wb: WorkBook; xlsx: typeof import('xlsx') } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [active, setActive] = useState('');

  useEffect(() => {
    let cancelled = false;
    setBook(null);
    setError(null);
    (async () => {
      try {
        const [xlsx, buf] = await Promise.all([import('xlsx'), blob.arrayBuffer()]);
        const wb = xlsx.read(buf, { type: 'array', sheetRows: MAX_SHEET_ROWS + 1 });
        if (cancelled) return;
        setBook({ wb, xlsx });
        setActive(wb.SheetNames[0] ?? '');
      } catch {
        if (!cancelled) setError('Не удалось прочитать таблицу. Скачайте файл.');
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [blob]);

  const view = useMemo(
    () => (book && active ? buildSheetView(book.wb, active, book.xlsx) : null),
    [book, active],
  );

  if (error) return <Alert type="error" showIcon message={error} />;
  if (!book || !view) {
    return (
      <div className={styles.previewCenter}>
        <Spin />
      </div>
    );
  }

  const names = book.wb.SheetNames;
  return (
    <div className={styles.sheetWrap}>
      {names.length > 1 ? (
        <div className={styles.sheetTabs}>
          <Segmented size="middle" value={active} options={names} onChange={(v) => setActive(String(v))} />
        </div>
      ) : null}
      {view.truncated ? (
        <Alert
          type="info"
          showIcon
          className={styles.sheetNote}
          message={`Показаны первые ${MAX_SHEET_ROWS} строк и ${MAX_SHEET_COLS} колонок — скачайте файл целиком`}
        />
      ) : null}
      <div className={styles.sheetScroll}>
        {view.rows.length === 0 ? (
          <div className={styles.previewCenter}>Лист пуст</div>
        ) : (
          <table className={styles.sheetTable}>
            <tbody>
              {view.rows.map((r, ri) => (
                <tr key={ri}>
                  {r.map((c, ci) => (
                    <td key={ci}>{c}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
};
