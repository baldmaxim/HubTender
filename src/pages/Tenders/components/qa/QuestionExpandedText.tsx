import { FC, KeyboardEvent, useState } from 'react';
import { Alert, Button, Input } from 'antd';
import { EditOutlined } from '@ant-design/icons';
import { patchQaQuestion } from '../../../../lib/api/tenderQa';
import type { IQaAttachmentMeta, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { AttachmentUpload } from './AttachmentUpload';
import { questionRef } from './qaFormat';
import type { IQuestionPermissions } from './questionRules';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedTextProps {
  tenderNumber: string;
  question: IQaQuestion;
  /** null — карточка ещё грузится (вложения не показываем). */
  attachments: IQaAttachmentMeta[] | null;
  perms: IQuestionPermissions;
  rowVersion: number;
  busy: boolean;
  mutate: (run: () => Promise<unknown>, mineText?: string) => Promise<boolean>;
  onAttachmentsChanged: () => void;
}

/** Секция «Вопрос» в раскрытии строки: текст (правка на месте), реквизиты, вложения. */
export const QuestionExpandedText: FC<IQuestionExpandedTextProps> = ({
  tenderNumber,
  question,
  attachments,
  perms,
  rowVersion,
  busy,
  mutate,
  onAttachmentsChanged,
}) => {
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState(question.text);

  const ref = questionRef(question);
  const save = async () => {
    const next = text.trim();
    if (!next || next === question.text.trim()) {
      setEditing(false);
      return;
    }
    const ok = await mutate(() => patchQaQuestion(tenderNumber, question.id, rowVersion, { text: next }), next);
    if (ok) setEditing(false);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      void save();
    } else if (e.key === 'Escape') {
      e.stopPropagation();
      setEditing(false);
    }
  };

  return (
    <section className={styles.section}>
      <div className={styles.sectionHead}>
        <span className={styles.label}>Вопрос</span>
        {ref ? <span className={styles.meta}>{ref}</span> : null}
        {perms.canEditExternal && !editing ? (
          <Button
            type="text"
            size="small"
            className={styles.smallBtn}
            icon={<EditOutlined />}
            aria-label="Править текст вопроса"
            onClick={() => {
              setText(question.text);
              setEditing(true);
            }}
          >
            править
          </Button>
        ) : null}
      </div>
      {question.status === 'withdrawn' && question.withdraw_reason ? (
        <Alert type="error" showIcon message="Вопрос снят" description={question.withdraw_reason} />
      ) : null}
      {question.status === 'draft' && question.return_reason ? (
        <Alert type="warning" showIcon message="Возвращён в черновик" description={question.return_reason} />
      ) : null}
      {editing ? (
        <>
          <Input.TextArea
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={handleKeyDown}
            autoFocus
            autoSize={{ minRows: 2, maxRows: 12 }}
            maxLength={32000}
            allowClear
            aria-label="Текст вопроса"
          />
          <div className={styles.actionsRow}>
            <Button onClick={() => setEditing(false)}>Отмена</Button>
            <Button type="primary" disabled={busy || !text.trim()} onClick={() => void save()}>
              Сохранить
            </Button>
          </div>
        </>
      ) : (
        <div className={styles.fullText}>{question.text}</div>
      )}
      {attachments && attachments.length > 0 ? (
        <div className={styles.compactAtt}>
          <AttachmentList
            tenderNumber={tenderNumber}
            items={attachments}
            canDelete={perms.canDeleteAttachment}
            onDeleted={onAttachmentsChanged}
          />
        </div>
      ) : null}
      {attachments && question.status !== 'withdrawn' ? (
        <AttachmentUpload
          tenderNumber={tenderNumber}
          ownerType="question"
          ownerId={question.id}
          showExternal
          onUploaded={onAttachmentsChanged}
        />
      ) : null}
    </section>
  );
};
