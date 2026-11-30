import { FC } from 'react';
import { Button, Checkbox, Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { questionRef } from './qaFormat';
import styles from './qaPackages.module.css';

export interface IWizardEntry {
  question: IQaQuestionItem;
  checked: boolean;
}

interface IWizardListProps {
  entries: IWizardEntry[];
  onToggle: (index: number) => void;
  onMove: (index: number, delta: -1 | 1) => void;
}

/** Кандидаты: чекбокс, порядок стрелками (кнопки ≥ 44 px). */
export const PackageWizardList: FC<IWizardListProps> = ({ entries, onToggle, onMove }) => (
  <div>
    {entries.map((entry, index) => {
      const q = entry.question;
      const ref = questionRef(q);
      return (
        <div key={q.id} className={styles.pickRow}>
          <Checkbox
            checked={entry.checked}
            onChange={() => onToggle(index)}
            aria-label={`Включить В-${q.seq} в пакет`}
          />
          <div className={styles.pickMain}>
            <strong>В-{q.seq}</strong>
            {ref ? <span className={styles.muted}>{ref}</span> : null}
            <span className={styles.clamp3}>{q.text}</span>
          </div>
          <div className={styles.moveBtns}>
            <Button
              className={styles.moveBtn}
              icon={<ArrowUpOutlined />}
              disabled={index === 0}
              aria-label={`Поднять В-${q.seq}`}
              onClick={() => onMove(index, -1)}
            />
            <Button
              className={styles.moveBtn}
              icon={<ArrowDownOutlined />}
              disabled={index === entries.length - 1}
              aria-label={`Опустить В-${q.seq}`}
              onClick={() => onMove(index, 1)}
            />
          </div>
        </div>
      );
    })}
  </div>
);

interface IPreviewRow {
  key: string;
  no: number;
  ref: string;
  text: string;
  basis: string;
}

interface IPreviewProps {
  selected: IQaQuestionItem[];
  includeNotes: boolean;
}

/** Предпросмотр ровно колонок формы: № | Раздел, шифр, лист | Вопрос | Основание | Ответ заказчика (пусто). */
export const PackagePreviewTable: FC<IPreviewProps> = ({ selected, includeNotes }) => {
  const rows: IPreviewRow[] = selected.map((q, index) => {
    const note = (q.external_note ?? '').trim();
    return {
      key: q.id,
      no: index + 1,
      ref: questionRef(q),
      text: includeNotes && note ? `${q.text}\nПояснение: ${note}` : q.text,
      basis: (q.basis ?? '').trim(),
    };
  });

  const columns: ColumnsType<IPreviewRow> = [
    { title: '№', dataIndex: 'no', width: 50 },
    { title: 'Раздел, шифр, лист', dataIndex: 'ref', width: 160 },
    { title: 'Вопрос', dataIndex: 'text', width: 320, render: (t: string) => <span className={styles.pre}>{t}</span> },
    { title: 'Основание', dataIndex: 'basis', width: 160 },
    { title: 'Ответ заказчика', key: 'answer', width: 160, render: () => null },
  ];

  return (
    <div className={styles.tableWrap}>
      <Table<IPreviewRow>
        size="small"
        rowKey="key"
        columns={columns}
        dataSource={rows}
        scroll={{ x: 850 }}
        pagination={{ pageSize: 10, hideOnSinglePage: true, showSizeChanger: false }}
        locale={{ emptyText: 'Отметьте вопросы для пакета' }}
      />
    </div>
  );
};
