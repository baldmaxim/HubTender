import { FC, useEffect, useMemo, useState } from 'react';
import { Button, Select } from 'antd';
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons';
import { fetchQaQuestion } from '../../../../lib/api/tenderQa';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { questionLabel, truncate } from './qaFormat';
import styles from './qa.module.css';

export interface ILinkDraft {
  key: string;
  question_id: string | null;
  answer_id: string | null;
}

interface ILinkRowProps {
  tenderNumber: string;
  row: ILinkDraft;
  questionOptions: Array<{ value: string; label: string }>;
  onChange: (next: ILinkDraft) => void;
  onRemove: () => void;
}

const LinkRow: FC<ILinkRowProps> = ({ tenderNumber, row, questionOptions, onChange, onRemove }) => {
  const [answers, setAnswers] = useState<Array<{ value: string; label: string }>>([]);

  useEffect(() => {
    let cancelled = false;
    if (!row.question_id) {
      setAnswers([]);
      return undefined;
    }
    fetchQaQuestion(tenderNumber, row.question_id)
      .then((card) => {
        if (cancelled) return;
        setAnswers(
          (card.answers ?? []).map((a) => ({
            value: a.id,
            label: `Ответ, версия ${a.version_no}: ${truncate(a.text.replace(/\s+/g, ' '), 60)}`,
          })),
        );
      })
      .catch(() => {
        if (!cancelled) setAnswers([]);
      });
    return () => {
      cancelled = true;
    };
  }, [tenderNumber, row.question_id]);

  return (
    <div className={styles.linkRow}>
      <Select
        className={styles.linkQuestion}
        value={row.question_id}
        options={questionOptions}
        onChange={(v) => onChange({ ...row, question_id: v ?? null, answer_id: null })}
        showSearch
        optionFilterProp="label"
        placeholder="Вопрос"
      />
      <Select
        className={styles.linkAnswer}
        value={row.answer_id}
        options={answers}
        onChange={(v) => onChange({ ...row, answer_id: v ?? null })}
        allowClear
        disabled={!row.question_id || answers.length === 0}
        placeholder={answers.length === 0 ? 'Ответов нет' : 'Ответ (необязательно)'}
      />
      <Button icon={<DeleteOutlined />} aria-label="Убрать связь" onClick={onRemove} />
    </div>
  );
};

interface IClarificationLinksEditorProps {
  tenderNumber: string;
  questions: IQaQuestionItem[];
  value: ILinkDraft[];
  onChange: (next: ILinkDraft[]) => void;
}

/** Связи уточнения с вопросами и конкретными ответами. */
export const ClarificationLinksEditor: FC<IClarificationLinksEditorProps> = ({
  tenderNumber,
  questions,
  value,
  onChange,
}) => {
  const questionOptions = useMemo(
    () => questions.map((q) => ({ value: q.id, label: questionLabel(q.seq, q.text) })),
    [questions],
  );

  return (
    <div className={styles.links}>
      {value.map((row) => (
        <LinkRow
          key={row.key}
          tenderNumber={tenderNumber}
          row={row}
          questionOptions={questionOptions}
          onChange={(next) => onChange(value.map((r) => (r.key === row.key ? next : r)))}
          onRemove={() => onChange(value.filter((r) => r.key !== row.key))}
        />
      ))}
      <Button
        icon={<PlusOutlined />}
        onClick={() =>
          onChange([...value, { key: `new-${Date.now()}-${value.length}`, question_id: null, answer_id: null }])
        }
      >
        Связать с вопросом
      </Button>
    </div>
  );
};
