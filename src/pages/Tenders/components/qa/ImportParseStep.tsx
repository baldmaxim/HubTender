import { FC, useMemo, useState } from 'react';
import { Alert, App, Button, InputNumber, Select, Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { parseQaImport } from '../../../../lib/api/tenderQaImports';
import type {
  IQaImportColumns,
  IQaImportResult,
  IQaImportSheet,
  IQaPackage,
  IQaXlsxUpload,
  QaImportColumnKey,
} from '../../../../lib/api/tenderQaPackages.types';
import {
  EMPTY_IMPORT_COLUMNS,
  IMPORT_COLUMN_KEYS,
  IMPORT_COLUMN_LABELS,
  columnLetter,
  packageOptions,
} from './importMeta';
import { truncate } from './qaFormat';
import styles from './qaPackages.module.css';

interface IImportParseStepProps {
  tenderNumber: string;
  upload: IQaXlsxUpload;
  packages: IQaPackage[];
  onParsed: (result: IQaImportResult) => void;
}

const columnsOf = (sheet: IQaImportSheet | undefined): IQaImportColumns => ({
  ...EMPTY_IMPORT_COLUMNS,
  ...(sheet?.detected.columns ?? {}),
});

/** Лист по умолчанию: первый, где найдена шапка с колонкой ответа. */
const pickSheet = (sheets: IQaImportSheet[]): IQaImportSheet | undefined =>
  sheets.find((s) => s.detected.header_row > 0 && (s.detected.columns.answer ?? -1) >= 0) ?? sheets[0];

/** Шаг 2 (Excel): лист, строка шапки, сопоставление колонок, пакет, предпросмотр листа. */
export const ImportParseStep: FC<IImportParseStepProps> = ({ tenderNumber, upload, packages, onParsed }) => {
  const { message } = App.useApp();
  const { sheets, source } = upload;
  const first = useMemo(() => pickSheet(sheets), [sheets]);
  const [sheetName, setSheetName] = useState<string | undefined>(first?.name);
  const [headerRow, setHeaderRow] = useState<number>(first?.detected.header_row || 1);
  const [columns, setColumns] = useState<IQaImportColumns>(columnsOf(first));
  const [packageId, setPackageId] = useState<string | undefined>(
    upload.detected_package_id ?? source.package_id ?? undefined,
  );
  const [busy, setBusy] = useState(false);

  const sheet = sheets.find((s) => s.name === sheetName);
  const preview = sheet?.rows_preview ?? [];
  const detectedMax = Math.max(-1, ...Object.values(sheet?.detected.columns ?? {}), ...Object.values(columns)) + 1;
  const colCount = preview.reduce((max, r) => Math.max(max, r.length), detectedMax);
  const headerCells = preview[headerRow - 1] as string[] | undefined;

  const changeSheet = (name: string) => {
    const next = sheets.find((s) => s.name === name);
    setSheetName(name);
    setHeaderRow(next?.detected.header_row || 1);
    setColumns(columnsOf(next));
  };

  const columnOptions = useMemo(() => {
    const opts = [{ value: -1, label: '— нет —' }];
    for (let i = 0; i < colCount; i += 1) {
      const title = (headerCells?.[i] ?? '').trim();
      opts.push({ value: i, label: title ? `${columnLetter(i)} — ${truncate(title, 40)}` : columnLetter(i) });
    }
    return opts;
  }, [colCount, headerCells]);

  const previewColumns: ColumnsType<{ key: number; cells: string[] }> = [
    { title: '#', dataIndex: 'key', width: 40, render: (n: number) => n + 1 },
    ...Array.from({ length: colCount }, (_, i) => ({
      title: columnLetter(i),
      key: String(i),
      width: 140,
      render: (_: unknown, rec: { cells: string[] }) => truncate(rec.cells[i] ?? '', 80),
    })),
  ];

  const handleParse = async () => {
    if (!sheetName) return;
    if (columns.answer < 0) {
      message.warning('Укажите колонку «Ответ заказчика»');
      return;
    }
    setBusy(true);
    try {
      const result = await parseQaImport(tenderNumber, source.id, {
        sheet: sheetName,
        header_row: headerRow,
        columns,
        package_id: packageId,
      });
      onParsed(result);
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={styles.stack}>
      {upload.package_note ? <Alert type="info" showIcon message={upload.package_note} /> : null}
      <label className={styles.stack}>
        <span>Лист</span>
        <Select
          className={styles.fullWidth}
          value={sheetName}
          options={sheets.map((s) => ({ value: s.name, label: s.name }))}
          onChange={changeSheet}
        />
      </label>
      <label className={styles.stack}>
        <span>Строка шапки (номер строки листа)</span>
        <InputNumber
          className={styles.fullWidth}
          min={1}
          max={5000}
          precision={0}
          value={headerRow}
          onChange={(v) => setHeaderRow(v ?? 1)}
        />
      </label>
      {IMPORT_COLUMN_KEYS.map((key: QaImportColumnKey) => (
        <label key={key} className={styles.stack}>
          <span>{IMPORT_COLUMN_LABELS[key]}</span>
          <Select
            className={styles.fullWidth}
            value={columns[key]}
            options={columnOptions}
            onChange={(v: number) => setColumns((prev) => ({ ...prev, [key]: v }))}
          />
        </label>
      ))}
      <label className={styles.stack}>
        <span>Пакет</span>
        <Select
          className={styles.fullWidth}
          value={packageId}
          options={packageOptions(packages)}
          allowClear
          placeholder="Не указан"
          onChange={(v?: string) => setPackageId(v)}
        />
      </label>

      <span className={styles.muted}>Первые строки листа (шапка выделена):</span>
      <div className={styles.tableWrap}>
        <Table<{ key: number; cells: string[] }>
          size="small"
          rowKey="key"
          className={styles.previewTable}
          columns={previewColumns}
          dataSource={preview.map((cells, key) => ({ key, cells }))}
          pagination={false}
          scroll={{ x: 'max-content' }}
          rowClassName={(rec) => (rec.key === headerRow - 1 ? styles.headerRowMark : '')}
        />
      </div>

      <div>
        <Button type="primary" loading={busy} onClick={() => void handleParse()}>
          Разобрать
        </Button>
      </div>
    </div>
  );
};
