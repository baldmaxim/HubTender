import { FC, useState } from 'react';
import { Button, Checkbox, Empty, Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { IQaImportRow } from '../../../../lib/api/tenderQaPackages.types';
import {
  ImportAnswerCell,
  ImportControlsCell,
  ImportQuestionCell,
  ImportResultCell,
  ImportSourceCell,
} from './ImportRowCells';
import { isRowLocked, isRowSelectable, type IImportRowEditing } from './importRowTypes';
import styles from './qaPackages.module.css';

const CARDS_PAGE = 20;

interface IImportRowsTableProps {
  rows: IQaImportRow[];
  cards: boolean;
  editing: IImportRowEditing;
  selected: ReadonlySet<string>;
  onSelectionChange: (ids: string[]) => void;
}

/** Строки предпросмотра: таблица (≥ 1200 px) или карточки (< 1200 px); пагинация обязательна. */
export const ImportRowsTable: FC<IImportRowsTableProps> = ({ rows, cards, editing, selected, onSelectionChange }) => {
  const [shown, setShown] = useState(CARDS_PAGE);

  if (rows.length === 0) return <Empty description="Строк нет" />;

  // Меняем только переданные строки: выбор строк, скрытых фильтром или другой страницей, сохраняется.
  const applyDelta = (ids: string[], checked: boolean) => {
    const next = new Set(selected);
    ids.forEach((id) => (checked ? next.add(id) : next.delete(id)));
    onSelectionChange(Array.from(next));
  };

  if (cards) {
    return (
      <div className={styles.stack}>
        {rows.slice(0, shown).map((row) => (
          <div key={row.id} className={styles.card}>
            <Checkbox
              checked={selected.has(row.id)}
              disabled={isRowLocked(row) || !isRowSelectable(row)}
              onChange={(e) => applyDelta([row.id], e.target.checked)}
            >
              Строка {row.locator}
            </Checkbox>
            <ImportSourceCell row={row} editing={editing} />
            <ImportAnswerCell row={row} editing={editing} />
            <ImportQuestionCell row={row} editing={editing} />
            <ImportResultCell row={row} editing={editing} />
            <ImportControlsCell row={row} editing={editing} />
          </div>
        ))}
        {shown < rows.length ? (
          <Button onClick={() => setShown((n) => n + CARDS_PAGE)}>Показать ещё ({rows.length - shown})</Button>
        ) : null}
      </div>
    );
  }

  const columns: ColumnsType<IQaImportRow> = [
    { title: 'Ответ', render: (_: unknown, row) => <ImportAnswerCell row={row} editing={editing} /> },
    { title: '№ / ID', width: '18%', render: (_: unknown, row) => <ImportSourceCell row={row} editing={editing} /> },
    { title: 'Вопрос', width: '24%', render: (_: unknown, row) => <ImportQuestionCell row={row} editing={editing} /> },
    { title: 'Результат', width: 184, render: (_: unknown, row) => <ImportResultCell row={row} editing={editing} /> },
    { title: 'Вид ответа', width: 184, render: (_: unknown, row) => <ImportControlsCell row={row} editing={editing} /> },
  ];

  return (
    <div className={styles.tableWrap}>
      <Table<IQaImportRow>
        size="small"
        rowKey="id"
        columns={columns}
        dataSource={rows}
        tableLayout="fixed"
        pagination={{ pageSize: 20, hideOnSinglePage: true, showSizeChanger: false }}
        rowSelection={{
          selectedRowKeys: Array.from(selected),
          getCheckboxProps: (row) => ({ disabled: isRowLocked(row) || !isRowSelectable(row) }),
          onSelect: (row, checked) => applyDelta([row.id], checked),
          onSelectMultiple: (checked, _rows, changed) => applyDelta(changed.map((r) => r.id), checked),
          onSelectAll: (checked, _rows, changed) => applyDelta(changed.map((r) => r.id), checked),
        }}
      />
    </div>
  );
};
