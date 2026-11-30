import { FC, ReactNode, useMemo, useRef, useState } from 'react';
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
import pageStyles from './qaPage.module.css';

interface IQuestionsViewProps {
  items: IQaQuestionItem[];
  loading: boolean;
  error: IQaErrorInfo | null;
  onOpen: (id: string) => void;
  /** Выбранный вопрос (подсветка строки). */
  selectedId: string | null;
  /** Список рядом с карточкой: узкий набор колонок (остальное — в карточке). */
  compact: boolean;
  /** Строка быстрого добавления над таблицей. */
  addRow?: ReactNode;
}

/** Сравнение дат YYYY-MM-DD: пустые — в конец при сортировке по возрастанию. */
const compareDates = (a: string | null, b: string | null): number => {
  if (a === b) return 0;
  if (a === null) return 1;
  if (b === null) return -1;
  return a < b ? -1 : 1;
};

const renderDate = (iso: string | null) => (iso ? formatDate(iso) : <span className={styles.muted}>—</span>);

const questionCell = (text: string) => <span className={styles.fullText}>{text}</span>;

const answerCell = (q: IQaQuestionItem) =>
  q.last_answer ? <span className={styles.fullText}>{q.last_answer.text}</span> : <span className={styles.muted}>—</span>;

const seqColumn: ColumnsType<IQaQuestionItem>[number] = {
  title: 'В-№',
  dataIndex: 'seq',
  width: 76,
  sorter: (a, b) => a.seq - b.seq,
  defaultSortOrder: 'descend',
  render: (seq: number, q) => (
    <span>
      В-{seq}
      {q.direction === 'incoming' ? <Tag color="purple">Доп. вопрос</Tag> : null}
    </span>
  ),
};

const statusColumn: ColumnsType<IQaQuestionItem>[number] = {
  title: 'Статус',
  dataIndex: 'status',
  width: 140,
  render: (status: IQaQuestionItem['status']) => (
    <Tag color={QUESTION_STATUS_META[status].color}>{QUESTION_STATUS_META[status].label}</Tag>
  ),
};

const refColumn: ColumnsType<IQaQuestionItem>[number] = {
  title: 'Раздел, шифр, лист',
  width: 150,
  render: (_: unknown, q) => <span className={styles.fullText}>{questionRef(q) || '—'}</span>,
};

const sentColumn: ColumnsType<IQaQuestionItem>[number] = {
  title: 'Отправлен',
  dataIndex: 'sent_date',
  width: 104,
  sorter: (a, b) => compareDates(a.sent_date, b.sent_date),
  render: renderDate,
};

/** Вопрос и последний ответ — главные колонки: без обрезки, ширины с запасом под перенос строк. */
const questionColumn = (width?: number | string): ColumnsType<IQaQuestionItem>[number] => ({
  title: 'Вопрос',
  dataIndex: 'text',
  width,
  render: questionCell,
});

const answerColumn = (width?: number | string): ColumnsType<IQaQuestionItem>[number] => ({
  title: 'Последний ответ',
  width,
  render: (_: unknown, q) => answerCell(q),
});

/**
 * Рядом с карточкой — без горизонтальной прокрутки: вопрос и ответ делят всё свободное место,
 * остальное (ответственный, даты, пакеты) видно в карточке.
 */
const COMPACT_COLUMNS: ColumnsType<IQaQuestionItem> = [
  { ...seqColumn, width: 80 },
  { ...statusColumn, width: 120 },
  { ...refColumn, width: 120 },
  questionColumn('42%'),
  answerColumn('30%'),
];

const FULL_COLUMNS: ColumnsType<IQaQuestionItem> = [
  seqColumn,
  statusColumn,
  sentColumn,
  refColumn,
  questionColumn(380),
  {
    title: 'Ответственный',
    dataIndex: 'responsible_name',
    width: 140,
    render: (name: string | null) => name ?? <span className={styles.muted}>—</span>,
  },
  {
    title: 'Ответ получен',
    dataIndex: 'answer_date',
    width: 110,
    sorter: (a, b) => compareDates(a.answer_date, b.answer_date),
    render: renderDate,
  },
  answerColumn(320),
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

/** Список вопросов: поиск, фильтры, строка добавления, таблица (≥ 768 px) или карточки (< 768 px). */
export const QuestionsView: FC<IQuestionsViewProps> = ({ items, loading, error, onOpen, selectedId, compact, addRow }) => {
  const { isMobile } = useIsMobile();
  const wrapRef = useRef<HTMLDivElement>(null);
  const [filters, setFilters] = useState<IQuestionFilters>(EMPTY_QUESTION_FILTERS);
  const options = useMemo(() => buildFilterOptions(items), [items]);
  const filtered = useMemo(() => filterQuestions(items, filters), [items, filters]);
  // Карточки — в том же порядке, что таблица по умолчанию: новые вопросы сверху.
  const newestFirst = useMemo(() => [...filtered].sort((a, b) => b.seq - a.seq), [filtered]);

  return (
    <div className={pageStyles.questionsView}>
      <QuestionFiltersBar
        value={filters}
        onChange={setFilters}
        sections={options.sections}
        responsibles={options.responsibles}
        packages={options.packages}
      />
      {addRow}
      {error ? <div className={styles.errorText}>Не удалось загрузить список: {error.message}</div> : null}
      {isMobile ? (
        <QuestionCards items={newestFirst} onOpen={onOpen} />
      ) : (
        <div ref={wrapRef} className={pageStyles.tableScroll}>
          <Table<IQaQuestionItem>
            size="small"
            rowKey="id"
            columns={compact ? COMPACT_COLUMNS : FULL_COLUMNS}
            dataSource={filtered}
            loading={loading}
            scroll={compact ? undefined : { x: 1600 }}
            sticky={{ getContainer: () => wrapRef.current ?? window }}
            pagination={{ pageSize: 50, hideOnSinglePage: true, showSizeChanger: false }}
            locale={{ emptyText: 'Вопросов нет' }}
            rowClassName={(q) => `${styles.rowClickable} ${q.id === selectedId ? pageStyles.rowSelected : ''}`}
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
