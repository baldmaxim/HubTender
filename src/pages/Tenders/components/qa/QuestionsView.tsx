import { FC, useMemo, useState } from 'react';
import { Table, Tag } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { CheckOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaErrorInfo, IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { QuestionCards } from './QuestionCards';
import { QuestionFiltersBar } from './QuestionFiltersBar';
import { formatDate, questionRef } from './qaFormat';
import {
  EMPTY_QUESTION_FILTERS,
  buildFilterOptions,
  filterQuestions,
  type IQuestionFilters,
} from './questionFilters';
import { QUESTION_STATUS_META } from './statusMeta';
import styles from './qa.module.css';

interface IQuestionsViewProps {
  items: IQaQuestionItem[];
  loading: boolean;
  error: IQaErrorInfo | null;
  onOpen: (id: string) => void;
}

/** Сравнение дат YYYY-MM-DD: пустые — в конец при сортировке по возрастанию. */
const compareDates = (a: string | null, b: string | null): number => {
  if (a === b) return 0;
  if (a === null) return 1;
  if (b === null) return -1;
  return a < b ? -1 : 1;
};

const renderDate = (iso: string | null) => (iso ? formatDate(iso) : <span className={styles.muted}>—</span>);

const columns: ColumnsType<IQaQuestionItem> = [
  {
    title: 'В-№',
    dataIndex: 'seq',
    width: 70,
    sorter: (a, b) => a.seq - b.seq,
    defaultSortOrder: 'descend',
    render: (seq: number, q) => (
      <span>
        В-{seq}
        {q.direction === 'incoming' ? <Tag color="purple">Доп. вопрос</Tag> : null}
      </span>
    ),
  },
  {
    title: 'Статус',
    dataIndex: 'status',
    width: 150,
    render: (status: IQaQuestionItem['status']) => (
      <Tag color={QUESTION_STATUS_META[status].color}>{QUESTION_STATUS_META[status].label}</Tag>
    ),
  },
  {
    title: 'Отправлен',
    dataIndex: 'sent_date',
    width: 110,
    sorter: (a, b) => compareDates(a.sent_date, b.sent_date),
    render: renderDate,
  },
  {
    title: 'Раздел, шифр, лист',
    width: 170,
    render: (_: unknown, q) => <span className={styles.clamp2}>{questionRef(q) || '—'}</span>,
  },
  {
    title: 'Вопрос',
    dataIndex: 'text',
    width: 320,
    render: (text: string) => <span className={styles.clamp2}>{text}</span>,
  },
  {
    title: 'Ответственный',
    dataIndex: 'responsible_name',
    width: 150,
    render: (name: string | null) => name ?? <span className={styles.muted}>—</span>,
  },
  {
    title: 'Ответ получен',
    dataIndex: 'answer_date',
    width: 110,
    sorter: (a, b) => compareDates(a.answer_date, b.answer_date),
    render: renderDate,
  },
  {
    title: 'Последний ответ',
    width: 260,
    render: (_: unknown, q) =>
      q.last_answer ? <span className={styles.clamp2}>{q.last_answer.text}</span> : <span className={styles.muted}>—</span>,
  },
  {
    title: 'Учтено',
    dataIndex: 'accounted_in_calc',
    width: 80,
    align: 'center',
    render: (v: boolean) => (v ? <CheckOutlined className={styles.accounted} aria-label="Учтено в расчёте" /> : null),
  },
  {
    title: 'Пакет',
    width: 100,
    render: (_: unknown, q) => (q.packages.length ? q.packages.map((p) => `№ ${p.number}`).join(', ') : '—'),
  },
];

/** Список вопросов: поиск, фильтры, таблица (≥ 768 px) или карточки (< 768 px). */
export const QuestionsView: FC<IQuestionsViewProps> = ({ items, loading, error, onOpen }) => {
  const { isMobile } = useIsMobile();
  const [filters, setFilters] = useState<IQuestionFilters>(EMPTY_QUESTION_FILTERS);
  const options = useMemo(() => buildFilterOptions(items), [items]);
  const filtered = useMemo(() => filterQuestions(items, filters), [items, filters]);

  return (
    <div className={styles.view}>
      <QuestionFiltersBar
        value={filters}
        onChange={setFilters}
        sections={options.sections}
        responsibles={options.responsibles}
        packages={options.packages}
      />
      {error ? <div className={styles.errorText}>Не удалось загрузить список: {error.message}</div> : null}
      {isMobile ? (
        <QuestionCards items={filtered} onOpen={onOpen} />
      ) : (
        <div className={styles.tableWrap}>
          <Table<IQaQuestionItem>
            size="small"
            rowKey="id"
            columns={columns}
            dataSource={filtered}
            loading={loading}
            scroll={{ x: 1000 }}
            pagination={{ pageSize: 50, hideOnSinglePage: true, showSizeChanger: false }}
            locale={{ emptyText: 'Вопросов нет' }}
            rowClassName={() => styles.rowClickable}
            onRow={(q) => ({
              onClick: () => onOpen(q.id),
              onKeyDown: (e) => {
                if (e.key === 'Enter') onOpen(q.id);
              },
              tabIndex: 0,
              role: 'button',
            })}
          />
        </div>
      )}
    </div>
  );
};
