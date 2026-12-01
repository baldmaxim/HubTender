import { ReactNode } from 'react';
import type { ColumnsType } from 'antd/es/table';
import { CheckOutlined } from '@ant-design/icons';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import type { OptionalColumnKey } from './hooks/useQuestionColumns';
import { formatDate, questionRef } from './qaFormat';
import { AnswerText, DecisionText, QuestionNumber, QuestionStatusTag, QuestionTextCell } from './QuestionCells';
import { isDraftRow, type TQuestionRow } from './questionRows';
import styles from './qaQuestions.module.css';

const dash = <span className={styles.muted}>—</span>;

interface IBuildColumnsArgs {
  optional: OptionalColumnKey[];
  expandedIds: string[];
  renderDraft: () => ReactNode;
  renderMenu: (q: IQaQuestionItem) => ReactNode;
}

type TColumn = ColumnsType<TQuestionRow>[number];

/** Только для обычных строк: render получает TQuestionRow, черновик обрабатывается отдельно. */
const real =
  (render: (q: IQaQuestionItem) => ReactNode): TColumn['render'] =>
  (_value, row) =>
    isDraftRow(row) ? null : render(row);

const OPTIONAL_DEFS: Record<OptionalColumnKey, TColumn> = {
  ref: { title: 'Раздел, шифр, лист', width: 150, render: real((q) => <span className={styles.wrap}>{questionRef(q) || '—'}</span>) },
  responsible: { title: 'Ответственный', width: 130, render: real((q) => q.responsible_name ?? dash) },
  sent: { title: 'Отправлен', width: 104, render: real((q) => (q.sent_date ? formatDate(q.sent_date) : dash)) },
  answerDate: { title: 'Ответ получен', width: 110, render: real((q) => (q.answer_date ? formatDate(q.answer_date) : dash)) },
  package: {
    title: 'Пакет',
    width: 90,
    render: real((q) => (q.packages.length ? q.packages.map((p) => `№ ${p.number}`).join(', ') : dash)),
  },
  accounted: {
    title: 'Учтено',
    width: 80,
    align: 'center',
    render: real((q) => (q.accounted_in_calc ? <CheckOutlined className={styles.accounted} aria-label="Учтено в расчёте" /> : null)),
  },
};

/** Колонки таблицы вопросов; строка-черновик занимает все колонки после «№» (colSpan). */
export const buildQuestionColumns = ({ optional, expandedIds, renderDraft, renderMenu }: IBuildColumnsArgs): ColumnsType<TQuestionRow> => {
  const showRef = !optional.includes('ref');
  const columns: ColumnsType<TQuestionRow> = [
    {
      title: '№',
      width: 72,
      render: (_v, row) => (isDraftRow(row) ? <span className={styles.muted}>новый</span> : <QuestionNumber q={row} />),
    },
    {
      title: 'Вопрос',
      width: '38%',
      render: (_v, row) => (isDraftRow(row) ? renderDraft() : <QuestionTextCell q={row} showRef={showRef} expanded={expandedIds.includes(row.id)} />),
    },
    { title: 'Ответ', width: '24%', render: real((q) => <AnswerText q={q} />) },
    { title: 'Решение СУ-10', width: '24%', render: real((q) => <DecisionText q={q} />) },
    ...optional.map((key) => OPTIONAL_DEFS[key]),
    { title: 'Статус', width: 132, render: real((q) => <QuestionStatusTag q={q} />) },
    {
      title: <span className={styles.srOnly}>Действия</span>,
      width: 56,
      align: 'center',
      render: real((q) => renderMenu(q)),
    },
  ];
  const total = columns.length;
  return columns.map((col, i) => {
    if (i === 0) return col;
    return {
      ...col,
      onCell: (row: TQuestionRow) => (isDraftRow(row) ? { colSpan: i === 1 ? total - 1 : 0 } : {}),
    };
  });
};
