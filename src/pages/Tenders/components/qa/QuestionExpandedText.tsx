import { FC, useRef } from 'react';
import { Alert } from 'antd';
import type { IQaAttachmentMeta, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { AttachmentUpload } from './AttachmentUpload';
import type { IQuestionPermissions } from './questionRules';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedTextProps {
  tenderNumber: string;
  question: IQaQuestion;
  /** null — карточка ещё грузится (вложения не показываем). */
  attachments: IQaAttachmentMeta[] | null;
  perms: IQuestionPermissions;
  onAttachmentsChanged: () => void;
}

/** Файлы вопроса можно добавлять только до отправки заказчику. */
const UPLOAD_STATUSES: IQaQuestion['status'][] = ['draft', 'review', 'ready'];

/**
 * Секция вопроса в раскрытии: причины снятия/возврата и вложения. Текст вопроса здесь не повторяется —
 * он в строке; правка текста — «Подробнее». Добавление файлов (кнопка, Ctrl+V) — только до отправки.
 */
export const QuestionExpandedText: FC<IQuestionExpandedTextProps> = ({
  tenderNumber,
  question,
  attachments,
  perms,
  onAttachmentsChanged,
}) => {
  const sectionRef = useRef<HTMLElement>(null);
  const hasFiles = attachments !== null && attachments.length > 0;
  const canUpload = attachments !== null && UPLOAD_STATUSES.includes(question.status);
  const withdrawn = question.status === 'withdrawn' && Boolean(question.withdraw_reason);
  const returned = question.status === 'draft' && Boolean(question.return_reason);

  if (!hasFiles && !canUpload && !withdrawn && !returned) return null;

  return (
    <section ref={sectionRef} tabIndex={-1} className={`${styles.section} ${styles.pasteScope}`}>
      {withdrawn ? <Alert type="error" showIcon message="Вопрос снят" description={question.withdraw_reason} /> : null}
      {returned ? (
        <Alert type="warning" showIcon message="Возвращён в черновик" description={question.return_reason} />
      ) : null}
      {hasFiles || canUpload ? <span className={styles.sectionTitle}>Вложения вопроса</span> : null}
      {hasFiles ? (
        <AttachmentList
          tenderNumber={tenderNumber}
          items={attachments}
          canDelete={perms.canDeleteAttachment}
          onDeleted={onAttachmentsChanged}
        />
      ) : null}
      {canUpload ? (
        <AttachmentUpload
          tenderNumber={tenderNumber}
          ownerType="question"
          ownerId={question.id}
          showExternal
          pasteScopeRef={sectionRef}
          onUploaded={onAttachmentsChanged}
        />
      ) : null}
    </section>
  );
};
