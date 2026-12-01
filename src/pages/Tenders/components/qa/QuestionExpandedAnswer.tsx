import { FC, KeyboardEvent, useState } from 'react';
import { App, Button, Input } from 'antd';
import { EditOutlined } from '@ant-design/icons';
import { createQaAnswer, getQaErrorInfo } from '../../../../lib/api/tenderQa';
import type { IQaAnswer } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { useUnsavedField } from './hooks/useUnsavedGuard';
import { formatDate } from './qaFormat';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedAnswerProps {
  tenderNumber: string;
  questionId: string;
  /** Ответы по версиям (любой порядок); показывается только текущий (последний). */
  answers: IQaAnswer[];
  /** Можно вносить ответ вручную: исходящий вопрос, не закрыт и не снят. */
  canAnswer: boolean;
  canDeleteAttachment: (createdBy: string | null) => boolean;
  /** Перечитать карточку и список. */
  refresh: () => Promise<void>;
}

const answerDate = (a: IQaAnswer): string => formatDate(a.answer_date ?? a.confirmed_at);

const latestAnswer = (answers: IQaAnswer[]): IQaAnswer | null =>
  answers.reduce<IQaAnswer | null>((acc, a) => (acc === null || a.version_no > acc.version_no ? a : acc), null);

/**
 * Плашка «Ответ заказчика» на всю ширину: текущий ответ (с кнопкой «Изменить») либо поле ввода.
 * Файлы ответа приходят только импортом и здесь лишь показываются. Несохранённый ввод — под охраной.
 */
export const QuestionExpandedAnswer: FC<IQuestionExpandedAnswerProps> = ({
  tenderNumber,
  questionId,
  answers,
  canAnswer,
  canDeleteAttachment,
  refresh,
}) => {
  const { message } = App.useApp();
  const latest = latestAnswer(answers);
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState('');
  const [saving, setSaving] = useState(false);

  const inputVisible = canAnswer && (latest === null || editing);
  const dirty = inputVisible && text.trim() !== (latest?.text ?? '').trim();

  const reset = () => {
    setEditing(false);
    setText('');
  };

  const save = async (): Promise<boolean> => {
    const value = text.trim();
    if (!value) {
      message.warning('Введите текст ответа');
      return false;
    }
    if (latest && value === latest.text.trim()) {
      reset();
      return true;
    }
    setSaving(true);
    try {
      await createQaAnswer(tenderNumber, questionId, { text: value });
      reset();
      await refresh();
      return true;
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
      return false;
    } finally {
      setSaving(false);
    }
  };

  useUnsavedField(`answer:${questionId}`, { dirty, title: 'Ответ не сохранён', save, discard: reset });

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (!saving) void save();
    }
  };

  const startEdit = () => {
    setText(latest?.text ?? '');
    setEditing(true);
  };

  return (
    <section className={`${styles.plate} ${latest ? styles.plateAnswer : styles.plateEmpty}`}>
      <div className={styles.sectionHead}>
        <span className={styles.sectionTitle}>Ответ заказчика</span>
        {latest ? <span className={styles.meta}>{answerDate(latest)}</span> : null}
        <span className={styles.spacer} />
        {latest && canAnswer && !editing ? (
          <Button type="text" size="small" className={styles.smallBtn} icon={<EditOutlined />} onClick={startEdit}>
            Изменить
          </Button>
        ) : null}
      </div>

      {latest && !editing ? <div className={styles.fullText}>{latest.text}</div> : null}
      {latest && latest.attachments.length > 0 ? (
        <AttachmentList
          tenderNumber={tenderNumber}
          items={latest.attachments}
          canDelete={canDeleteAttachment}
          onDeleted={() => void refresh()}
        />
      ) : null}
      {!latest && !canAnswer ? <span className={styles.meta}>Ответа пока нет</span> : null}

      {inputVisible ? (
        <div className={styles.answerForm}>
          <Input.TextArea
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={handleKeyDown}
            autoFocus={editing}
            autoSize={{ minRows: 2, maxRows: 10 }}
            maxLength={32000}
            allowClear
            placeholder="Ответ заказчика (Ctrl+Enter — сохранить)"
            aria-label="Ответ заказчика"
          />
          <div className={styles.actionsRow}>
            {editing ? (
              <Button disabled={saving} onClick={reset}>
                Отмена
              </Button>
            ) : null}
            <Button type="primary" loading={saving} disabled={!dirty} onClick={() => void save()}>
              Сохранить ответ
            </Button>
          </div>
        </div>
      ) : null}
    </section>
  );
};
