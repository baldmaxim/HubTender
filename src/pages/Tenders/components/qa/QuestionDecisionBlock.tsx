import { FC, useState } from 'react';
import { Button, Checkbox, Input } from 'antd';
import type { IQaDecisionPatch, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { formatDateTime } from './qaFormat';
import styles from './qa.module.css';

interface IQuestionDecisionBlockProps {
  question: IQaQuestion;
  canDecide: boolean;
  /** Сохраняет; mine — введённое пользователем (для «Ваш вариант» при конфликте). Возвращает успех. */
  onSave: (patch: IQaDecisionPatch, mine: string) => Promise<boolean>;
}

const norm = (v: string | null | undefined): string => (v ?? '').trim();

/** «Принятое решение СУ-10»: решение, «Принято к сведению», «Учтено в расчёте» + примечание. */
export const QuestionDecisionBlock: FC<IQuestionDecisionBlockProps> = ({ question, canDecide, onSave }) => {
  const [decision, setDecision] = useState(question.decision_text ?? '');
  const [ack, setAck] = useState(question.acknowledged);
  const [accounted, setAccounted] = useState(question.accounted_in_calc);
  const [note, setNote] = useState(question.accounted_note ?? '');
  const [saving, setSaving] = useState(false);

  const patch: IQaDecisionPatch = {};
  if (norm(decision) !== norm(question.decision_text)) patch.decision_text = norm(decision) || null;
  if (ack !== question.acknowledged) patch.acknowledged = ack;
  if (accounted !== question.accounted_in_calc) patch.accounted_in_calc = accounted;
  if (norm(note) !== norm(question.accounted_note)) patch.accounted_note = norm(note) || null;
  const dirty = Object.keys(patch).length > 0;

  const handleSave = async () => {
    setSaving(true);
    const mine = [
      patch.decision_text !== undefined ? `Решение СУ-10: ${decision}` : '',
      patch.accounted_note !== undefined ? `Примечание к «Учтено»: ${note}` : '',
    ]
      .filter(Boolean)
      .join('\n\n');
    await onSave(patch, mine);
    setSaving(false);
  };

  return (
    <div className={styles.blockBody}>
      <Input.TextArea
        value={decision}
        onChange={(e) => setDecision(e.target.value)}
        autoSize={{ minRows: 3, maxRows: 12 }}
        maxLength={32000}
        allowClear
        disabled={!canDecide}
        placeholder="Решение СУ-10 по ответу или условию Заказчика"
      />
      <Checkbox checked={ack} disabled={!canDecide} onChange={(e) => setAck(e.target.checked)}>
        Принято к сведению
      </Checkbox>
      <Checkbox checked={accounted} disabled={!canDecide} onChange={(e) => setAccounted(e.target.checked)}>
        Учтено в расчёте
      </Checkbox>
      {accounted || note ? (
        <Input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          allowClear
          maxLength={2000}
          disabled={!canDecide}
          placeholder="Примечание: где и как учтено"
        />
      ) : null}
      {question.decision_at ? (
        <div className={styles.muted}>
          Решение: {question.decision_by_name ?? '—'}, {formatDateTime(question.decision_at)}
        </div>
      ) : null}
      {canDecide ? (
        <div>
          <Button type="primary" disabled={!dirty} loading={saving} onClick={() => void handleSave()}>
            Сохранить решение
          </Button>
        </div>
      ) : null}
    </div>
  );
};
