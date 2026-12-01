import { FC, KeyboardEvent, MouseEvent, ReactNode, RefObject } from 'react';
import { Table } from 'antd';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import type { OptionalColumnKey } from './hooks/useQuestionColumns';
import { buildQuestionColumns } from './questionColumns';
import { isDraftRow, type TQuestionRow } from './questionRows';
import styles from './qaQuestions.module.css';
import pageStyles from './qaPage.module.css';

export const QUESTIONS_PAGE_SIZE = 50;

interface IQuestionsTableProps {
  rows: TQuestionRow[];
  loading: boolean;
  optional: OptionalColumnKey[];
  expandedIds: string[];
  onToggle: (id: string) => void;
  highlightId: string | null;
  page: number;
  onPageChange: (page: number) => void;
  scrollRef: RefObject<HTMLDivElement>;
  renderDraft: () => ReactNode;
  renderMenu: (q: IQaQuestionItem) => ReactNode;
  renderExpanded: (q: IQaQuestionItem) => ReactNode;
}

/** Таблица вопросов: строка раскрывается по клику, первая строка может быть формой добавления. */
export const QuestionsTable: FC<IQuestionsTableProps> = ({
  rows,
  loading,
  optional,
  expandedIds,
  onToggle,
  highlightId,
  page,
  onPageChange,
  scrollRef,
  renderDraft,
  renderMenu,
  renderExpanded,
}) => {
  const handleClick = (q: IQaQuestionItem, e: MouseEvent) => {
    // Выделение текста мышью не должно раскрывать/сворачивать строку.
    if (window.getSelection()?.toString()) return;
    e.stopPropagation();
    onToggle(q.id);
  };

  const handleKey = (q: IQaQuestionItem, e: KeyboardEvent) => {
    if (e.target !== e.currentTarget) return;
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      onToggle(q.id);
    }
  };

  return (
    <div ref={scrollRef} className={pageStyles.tableScroll}>
      <Table<TQuestionRow>
        size="small"
        rowKey="id"
        className={styles.table}
        columns={buildQuestionColumns({ optional, expandedIds, renderDraft, renderMenu })}
        dataSource={rows}
        loading={loading}
        sticky={{ getContainer: () => scrollRef.current ?? window }}
        pagination={{
          current: page,
          onChange: onPageChange,
          pageSize: QUESTIONS_PAGE_SIZE,
          hideOnSinglePage: true,
          showSizeChanger: false,
        }}
        locale={{ emptyText: 'Вопросов нет' }}
        expandable={{
          expandedRowKeys: expandedIds,
          showExpandColumn: false,
          rowExpandable: (row) => !isDraftRow(row),
          expandedRowRender: (row) => (isDraftRow(row) ? null : renderExpanded(row)),
          expandedRowClassName: () => styles.expandedRow,
        }}
        rowClassName={(row) =>
          isDraftRow(row)
            ? styles.draftRowTr
            : `${styles.row} ${row.id === highlightId ? styles.rowNew : ''}`
        }
        onRow={(row) =>
          isDraftRow(row)
            ? {}
            : {
                onClick: (e) => handleClick(row, e),
                onKeyDown: (e) => handleKey(row, e),
                tabIndex: 0,
                role: 'button',
                'aria-expanded': expandedIds.includes(row.id),
              }
        }
      />
    </div>
  );
};
