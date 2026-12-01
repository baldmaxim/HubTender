import { FC, KeyboardEvent, useState } from 'react';
import { CheckOutlined } from '@ant-design/icons';
import { Button, Input, Tooltip } from 'antd';
import type { IQaDecisionPatch, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { useUnsavedField } from './hooks/useUnsavedGuard';
import { formatDateTime } from './qaFormat';
import styles from './qaQuestions.module.css';

interface IQuestionDecisionBlockProps {
  question: IQaQuestion;
  canDecide: boolean;
  busy: boolean;
  /** Сохраняет; mine — введённое пользователем (для «Ваш вариант» при конфликте). Возвращает успех. */
  onSave: (patch: IQaDecisionPatch, mine: string) => Promise<boolean>;
}

const norm = (v: string | null | undefined): string => (v ?? '').trim();

/** «Решение СУ-10» (необязательное): одна строка — подпись, текст, кнопка-галочка сохранения; ниже автор и дата. */
export const QuestionDecisionBlock: FC<IQuestionDecisionBlockProps> = ({
  question,
  canDecide,
  busy,
  onSave,
}) => {
  const [decision, setDecision] = useState(question.decision_text ?? '');

  const patch: IQaDecisionPatch = {};
  if (norm(decision) !== norm(question.decision_text)) patch.decision_text = norm(decision) || null;
  const dirty = Object.keys(patch).length > 0;

  const mine = patch.decision_text !== undefined ? `Решение СУ-10: ${decision}` : '';

  const hasDecision = norm(decision) !== '';

  useUnsavedField(`decision:${question.id}`, {
    dirty: canDecide && dirty,
    title: 'Решение не сохранено',
    save: () => onSave(patch, mine),
    discard: () => {
      setDecision(question.decision_text ?? '');
    },
  });

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && dirty && canDecide && !busy) {
      e.preventDefault();
      void onSave(patch, mine);
    }
  };

  const decisionMeta = question.decision_at
    ? `Решение: ${question.decision_by_name ?? '—'}, ${formatDateTime(question.decision_at)}`
    : null;

  return (
    <section className={styles.decisionRow}>
      <span className={styles.decisionLabel}>Решение СУ-10:</span>
      <div className={styles.decisionField}>
        <Input.TextArea
          value={decision}
          onChange={(e) => setDecision(e.target.value)}
          onKeyDown={handleKeyDown}
          autoSize={{ minRows: 1, maxRows: 6 }}
          maxLength={32000}
          allowClear
          disabled={!canDecide}
          placeholder="Решение СУ-10 по ответу или условию Заказчика"
          aria-label="Решение СУ-10"
        />
      </div>
      {canDecide ? (
        <Tooltip title="Сохранить решение (Ctrl+Enter)">
          <span className={styles.decisionSave}>
            <Button
              type={dirty ? 'primary' : 'default'}
              icon={<CheckOutlined />}
              disabled={!dirty}
              loading={busy}
              aria-label="Сохранить решение (Ctrl+Enter)"
              onClick={() => void onSave(patch, mine)}
            />
          </span>
        </Tooltip>
      ) : null}
      {decisionMeta ? <div className={`${styles.meta} ${styles.decisionNote}`}>{decisionMeta}</div> : null}
      {question.acknowledged && !hasDecision ? (
        <div className={`${styles.meta} ${styles.decisionNote}`}>Принято к сведению</div>
      ) : null}
    </section>
  );
};
