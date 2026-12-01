import { FC, ReactNode, useState } from 'react';
import { Button, Empty } from 'antd';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { AnswerText, DecisionText, QuestionNumber, QuestionStatusTag, QuestionTextCell } from './QuestionCells';
import styles from './qaQuestions.module.css';

const PAGE = 30;

interface IQuestionCardsProps {
  items: IQaQuestionItem[];
  expandedIds: string[];
  onToggle: (id: string) => void;
  highlightId: string | null;
  /** Карточка-черновик (форма добавления) — первая в списке. */
  draft: ReactNode;
  renderMenu: (q: IQaQuestionItem) => ReactNode;
  renderExpanded: (q: IQaQuestionItem) => ReactNode;
}

/** Карточки вопросов для экранов < 768 px; тап по шапке раскрывает карточку так же, как строку таблицы. */
export const QuestionCards: FC<IQuestionCardsProps> = ({
  items,
  expandedIds,
  onToggle,
  highlightId,
  draft,
  renderMenu,
  renderExpanded,
}) => {
  const [shown, setShown] = useState(PAGE);
  if (items.length === 0 && !draft) return <Empty description="Вопросов нет" />;

  return (
    <div className={styles.cards}>
      {draft ? <div className={styles.cardDraft}>{draft}</div> : null}
      {items.slice(0, shown).map((q) => {
        const expanded = expandedIds.includes(q.id);
        return (
          <div key={q.id} className={`${styles.qCard} ${q.id === highlightId ? styles.rowNew : ''}`}>
            <div className={styles.qCardHead}>
              <button
                type="button"
                className={styles.qCardMain}
                aria-expanded={expanded}
                onClick={() => onToggle(q.id)}
              >
                <span className={styles.qCardTop}>
                  <QuestionNumber q={q} />
                  <QuestionStatusTag q={q} />
                </span>
                <QuestionTextCell q={q} showRef expanded={expanded} />
                {expanded ? null : (
                  <>
                    <span className={styles.qCardLine}>
                      <span className={styles.muted}>Ответ:</span> <AnswerText q={q} />
                    </span>
                    <span className={styles.qCardLine}>
                      <span className={styles.muted}>Решение:</span> <DecisionText q={q} />
                    </span>
                  </>
                )}
              </button>
              <div className={styles.qCardMenu}>{renderMenu(q)}</div>
            </div>
            {expanded ? renderExpanded(q) : null}
          </div>
        );
      })}
      {shown < items.length ? (
        <Button onClick={() => setShown((n) => n + PAGE)}>Показать ещё ({items.length - shown})</Button>
      ) : null}
    </div>
  );
};
