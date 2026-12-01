import { FC, KeyboardEvent, useState } from 'react';
import { Button, Checkbox, Input } from 'antd';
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

/** «Решение СУ-10» (необязательное): текст решения, «Учтено в расчёте», «Сохранить решение». */
export const QuestionDecisionBlock: FC<IQuestionDecisionBlockProps> = ({
  question,
  canDecide,
  busy,
  onSave,
}) => {
  const [decision, setDecision] = useState(question.decision_text ?? '');
  const [accounted, setAccounted] = useState(question.accounted_in_calc);
  const [note, setNote] = useState(question.accounted_note ?? '');

  const patch: IQaDecisionPatch = {};
  if (norm(decision) !== norm(question.decision_text)) patch.decision_text = norm(decision) || null;
  if (accounted !== question.accounted_in_calc) patch.accounted_in_calc = accounted;
  if (norm(note) !== norm(question.accounted_note)) patch.accounted_note = norm(note) || null;
  const dirty = Object.keys(patch).length > 0;

  const mine = [
    patch.decision_text !== undefined ? `Решение СУ-10: ${decision}` : '',
    patch.accounted_note !== undefined ? `Примечание к «Учтено»: ${note}` : '',
  ]
    .filter(Boolean)
    .join('\n\n');

  const hasDecision = norm(decision) !== '';

  useUnsavedField(`decision:${question.id}`, {
    dirty: canDecide && dirty,
    title: 'Решение не сохранено',
    save: () => onSave(patch, mine),
    discard: () => {
      setDecision(question.decision_text ?? '');
      setAccounted(question.accounted_in_calc);
      setNote(question.accounted_note ?? '');
    },
  });

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && dirty && canDecide && !busy) {
      e.preventDefault();
      void onSave(patch, mine);
    }
  };

  return (
    <section className={`${styles.plate} ${styles.plateDecision}`}>
      <div className={styles.sectionHead}>
        <span className={styles.sectionTitle}>Решение СУ-10</span>
        <Checkbox checked={accounted} disabled={!canDecide} onChange={(e) => setAccounted(e.target.checked)}>
          Учтено в расчёте
        </Checkbox>
      </div>
      <Input.TextArea
        value={decision}
        onChange={(e) => setDecision(e.target.value)}
        onKeyDown={handleKeyDown}
        autoSize={{ minRows: 2, maxRows: 12 }}
        maxLength={32000}
        allowClear
        disabled={!canDecide}
        placeholder="Решение СУ-10 по ответу или условию Заказчика (Ctrl+Enter — сохранить)"
        aria-label="Решение СУ-10"
      />
      {accounted || note ? (
        <Input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          allowClear
          maxLength={2000}
          disabled={!canDecide}
          placeholder="Примечание: где и как учтено"
          aria-label="Примечание к «Учтено в расчёте»"
        />
      ) : null}
      {question.decision_at ? (
        <div className={styles.meta}>
          Решение: {question.decision_by_name ?? '—'}, {formatDateTime(question.decision_at)}
        </div>
      ) : null}
      {question.acknowledged && !hasDecision ? <div className={styles.meta}>Принято к сведению</div> : null}
      <div className={styles.actionsRow}>
        {canDecide ? (
          <Button type={dirty ? 'primary' : 'default'} disabled={!dirty || busy} onClick={() => void onSave(patch, mine)}>
            Сохранить решение
          </Button>
        ) : null}
      </div>
    </section>
  );
};
