import { FC, useState } from 'react';
import { Button, Empty, Tag } from 'antd';
import { CheckOutlined } from '@ant-design/icons';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { formatDate, questionRef } from './qaFormat';
import { QUESTION_STATUS_META } from './statusMeta';
import styles from './qa.module.css';

const PAGE = 30;

interface IQuestionCardsProps {
  items: IQaQuestionItem[];
  onOpen: (id: string) => void;
}

/** Карточки вопросов для экранов < 768 px. */
export const QuestionCards: FC<IQuestionCardsProps> = ({ items, onOpen }) => {
  const [shown, setShown] = useState(PAGE);
  if (items.length === 0) return <Empty description="Вопросов нет" />;

  return (
    <div className={styles.cards}>
      {items.slice(0, shown).map((q) => {
        const meta = QUESTION_STATUS_META[q.status];
        const ref = questionRef(q);
        return (
          <button key={q.id} type="button" className={styles.card} onClick={() => onOpen(q.id)}>
            <span className={styles.cardHead}>
              <strong>В-{q.seq}</strong>
              <Tag color={meta.color}>{meta.label}</Tag>
              {q.direction === 'incoming' ? <Tag color="purple">Доп. вопрос</Tag> : null}
              {q.accounted_in_calc ? (
                <span className={styles.accounted}>
                  <CheckOutlined aria-hidden /> Учтено
                </span>
              ) : null}
            </span>
            {ref ? <span className={styles.muted}>{ref}</span> : null}
            <span className={styles.fullText}>{q.text}</span>
            {q.responsible_name ? <span className={styles.muted}>Ответственный: {q.responsible_name}</span> : null}
            <span className={styles.muted}>
              Отправлен: {q.sent_date ? formatDate(q.sent_date) : '—'} · Ответ: {q.answer_date ? formatDate(q.answer_date) : '—'}
            </span>
            {q.last_answer ? <span className={styles.fullText}>Ответ: {q.last_answer.text}</span> : null}
            {q.packages.length ? (
              <span className={styles.muted}>Пакет: {q.packages.map((p) => `№ ${p.number}`).join(', ')}</span>
            ) : null}
          </button>
        );
      })}
      {shown < items.length ? (
        <Button onClick={() => setShown((n) => n + PAGE)}>Показать ещё ({items.length - shown})</Button>
      ) : null}
    </div>
  );
};
