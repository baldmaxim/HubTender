import { FC, KeyboardEvent, useState } from 'react';
import { App, Button, Collapse, Input } from 'antd';
import { createQaAnswer, getQaErrorInfo, uploadQaAttachment } from '../../../../lib/api/tenderQa';
import type { IQaAnswer } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { AttachmentUpload } from './AttachmentUpload';
import { AttachmentQueue } from './AttachmentQueue';
import { appendQueued, filesFromClipboard, type IQueuedFile } from './qaFiles';
import { formatDate } from './qaFormat';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedAnswerProps {
  tenderNumber: string;
  questionId: string;
  /** Ответы по версиям (любой порядок). */
  answers: IQaAnswer[];
  /** Можно вносить ответ вручную: исходящий вопрос, не закрыт и не снят. */
  canAnswer: boolean;
  canDeleteAttachment: (createdBy: string | null) => boolean;
  /** Перечитать карточку и список. */
  refresh: () => Promise<void>;
}

const answerDate = (a: IQaAnswer): string => formatDate(a.answer_date ?? a.confirmed_at);

/** Секция «Ответ заказчика»: последний ответ (ранние — «Ранее (N)») либо поле ручного ввода. */
export const QuestionExpandedAnswer: FC<IQuestionExpandedAnswerProps> = ({
  tenderNumber,
  questionId,
  answers,
  canAnswer,
  canDeleteAttachment,
  refresh,
}) => {
  const { message } = App.useApp();
  const sorted = [...answers].sort((a, b) => b.version_no - a.version_no);
  const latest = sorted[0] ?? null;
  const earlier = sorted.slice(1);
  const [adding, setAdding] = useState(false);
  const [text, setText] = useState('');
  const [queue, setQueue] = useState<IQueuedFile[]>([]);
  const [saving, setSaving] = useState(false);

  const showForm = canAnswer && (latest === null || adding);

  const save = async () => {
    const value = text.trim();
    if (!value) {
      message.warning('Введите текст ответа');
      return;
    }
    setSaving(true);
    try {
      const answer = await createQaAnswer(tenderNumber, questionId, { text: value });
      let failed = 0;
      for (const item of queue) {
        try {
          await uploadQaAttachment(tenderNumber, {
            ownerType: 'answer',
            ownerId: answer.id,
            isExternal: false,
            file: item.file,
          });
        } catch {
          failed += 1;
        }
      }
      if (failed) message.warning(`Ответ сохранён, не загружено файлов: ${failed}. Добавьте их кнопкой «+ файл»`);
      setText('');
      setQueue([]);
      setAdding(false);
      await refresh();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setSaving(false);
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (!saving) void save();
    }
  };

  return (
    <section className={styles.section}>
      <div className={styles.sectionHead}>
        <span className={styles.label}>Ответ заказчика{latest ? ` (${answerDate(latest)})` : ''}</span>
        {latest && canAnswer && !adding ? (
          <Button type="text" size="small" className={styles.smallBtn} onClick={() => setAdding(true)}>
            + Ещё ответ
          </Button>
        ) : null}
      </div>

      {latest ? (
        <>
          <div className={styles.fullText}>{latest.text}</div>
          {latest.attachments.length ? (
            <div className={styles.compactAtt}>
              <AttachmentList
                tenderNumber={tenderNumber}
                items={latest.attachments}
                canDelete={canDeleteAttachment}
                onDeleted={() => void refresh()}
              />
            </div>
          ) : null}
          {canAnswer ? (
            <AttachmentUpload
              tenderNumber={tenderNumber}
              ownerType="answer"
              ownerId={latest.id}
              onUploaded={() => void refresh()}
            />
          ) : null}
        </>
      ) : null}

      {!latest && !canAnswer ? <span className={styles.meta}>—</span> : null}

      {showForm ? (
        <div className={styles.answerForm}>
          <Input.TextArea
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={handleKeyDown}
            onPaste={(e) => {
              const files = filesFromClipboard(e.clipboardData);
              if (files.length === 0) return;
              e.preventDefault();
              setQueue(appendQueued(queue, files, false, (m) => message.error(m)));
            }}
            autoSize={{ minRows: 2, maxRows: 10 }}
            maxLength={32000}
            allowClear
            placeholder="Ответ заказчика (Ctrl+Enter — сохранить, Ctrl+V — вставить скриншот)"
            aria-label="Ответ заказчика"
          />
          <div className={styles.draftBar}>
            <AttachmentQueue value={queue} onChange={setQueue} variant="thumbs" disabled={saving} />
            <span className={styles.spacer} />
            {adding ? (
              <Button
                disabled={saving}
                onClick={() => {
                  setAdding(false);
                  setText('');
                  setQueue([]);
                }}
              >
                Отмена
              </Button>
            ) : null}
            <Button type="primary" loading={saving} onClick={() => void save()}>
              Сохранить ответ
            </Button>
          </div>
        </div>
      ) : null}

      {earlier.length ? (
        <Collapse
          size="small"
          ghost
          items={[
            {
              key: 'earlier',
              label: `Ранее (${earlier.length})`,
              children: (
                <ul className={styles.earlier}>
                  {earlier.map((a) => (
                    <li key={a.id}>
                      <div className={styles.meta}>{answerDate(a)}</div>
                      <div className={styles.fullText}>{a.text}</div>
                      {a.attachments.length ? (
                        <AttachmentList
                          tenderNumber={tenderNumber}
                          items={a.attachments}
                          canDelete={canDeleteAttachment}
                          onDeleted={() => void refresh()}
                        />
                      ) : null}
                    </li>
                  ))}
                </ul>
              ),
            },
          ]}
        />
      ) : null}
    </section>
  );
};
