import { FC } from 'react';
import { Alert } from 'antd';
import type { IQaAttachmentMeta, IQaQuestion } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedTextProps {
  tenderNumber: string;
  question: IQaQuestion;
  /** null — карточка ещё грузится (вложения не показываем). */
  attachments: IQaAttachmentMeta[] | null;
}

/**
 * Секция вопроса в раскрытии: причины снятия/возврата и вложения только для просмотра.
 * Текст вопроса здесь не повторяется — он в строке. Файлы добавляются и удаляются
 * при создании вопроса и в режиме редактирования.
 */
export const QuestionExpandedText: FC<IQuestionExpandedTextProps> = ({ tenderNumber, question, attachments }) => {
  const hasFiles = attachments !== null && attachments.length > 0;
  const withdrawn = question.status === 'withdrawn' && Boolean(question.withdraw_reason);
  const returned = question.status === 'draft' && Boolean(question.return_reason);

  if (!hasFiles && !withdrawn && !returned) return null;

  return (
    <section className={styles.section}>
      {withdrawn ? <Alert type="error" showIcon message="Вопрос снят" description={question.withdraw_reason} /> : null}
      {returned ? (
        <Alert type="warning" showIcon message="Возвращён в черновик" description={question.return_reason} />
      ) : null}
      {hasFiles ? (
        <>
          <span className={styles.sectionTitle}>Вложения вопроса</span>
          <AttachmentList tenderNumber={tenderNumber} items={attachments} />
        </>
      ) : null}
    </section>
  );
};
