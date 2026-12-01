import { FC, KeyboardEvent, useState } from 'react';
import { Button, Checkbox, Input, Tooltip } from 'antd';
import type { IQaDecisionPatch, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { formatDateTime } from './qaFormat';
import { CLOSE_HINT } from './statusMeta';
import styles from './qaQuestions.module.css';

interface IQuestionDecisionBlockProps {
  question: IQaQuestion;
  canDecide: boolean;
  /** Правила разрешают закрытие («Решено ✓»). */
  canClose: boolean;
  canReopen: boolean;
  busy: boolean;
  /** Сохраняет; mine — введённое пользователем (для «Ваш вариант» при конфликте). Возвращает успех. */
  onSave: (patch: IQaDecisionPatch, mine: string) => Promise<boolean>;
  /** Сохраняет patch (если не пуст) и закрывает вопрос с новым row_version. */
  onClose: (patch: IQaDecisionPatch, mine: string) => Promise<boolean>;
  onReopen: () => Promise<void>;
}

const norm = (v: string | null | undefined): string => (v ?? '').trim();

/** «Решение СУ-10»: текст решения, «Учтено в расчёте», «Принято к сведению», «Решено ✓», «Открыть снова». */
export const QuestionDecisionBlock: FC<IQuestionDecisionBlockProps> = ({
  question,
  canDecide,
  canClose,
  canReopen,
  busy,
  onSave,
  onClose,
  onReopen,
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
  const closed = question.status === 'closed';
  const showClose = canClose && !closed;

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && dirty && canDecide && !busy) {
      e.preventDefault();
      void onSave(patch, mine);
    }
  };

  return (
    <section className={styles.section}>
      <div className={styles.sectionHead}>
        <span className={styles.label}>Решение СУ-10</span>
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
        placeholder="Решение СУ-10 по ответу или условию Заказчика"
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
        {canReopen && closed ? (
          <Button disabled={busy} onClick={() => void onReopen()}>
            Открыть снова
          </Button>
        ) : null}
        {canDecide && dirty ? (
          <Button disabled={busy} onClick={() => void onSave(patch, mine)}>
            Сохранить
          </Button>
        ) : null}
        {showClose && !hasDecision && !question.acknowledged ? (
          <Button disabled={busy} onClick={() => void onClose({ ...patch, acknowledged: true }, mine)}>
            Принято к сведению
          </Button>
        ) : null}
        {showClose ? (
          <Tooltip title={hasDecision || question.acknowledged ? undefined : CLOSE_HINT}>
            <span>
              <Button
                type="primary"
                disabled={busy || !(hasDecision || question.acknowledged)}
                onClick={() => void onClose(patch, mine)}
              >
                Решено ✓
              </Button>
            </span>
          </Tooltip>
        ) : null}
      </div>
    </section>
  );
};
