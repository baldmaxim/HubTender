import { FC } from 'react';
import type { IQaAnswer } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { formatDate } from './qaFormat';
import styles from './qaQuestions.module.css';

interface IQuestionExpandedAnswerProps {
  tenderNumber: string;
  /** Ответы по версиям (любой порядок); показывается только текущий (последний). */
  answers: IQaAnswer[];
  canDeleteAttachment: (createdBy: string | null) => boolean;
  /** Перечитать карточку и список. */
  refresh: () => Promise<void>;
}

const answerDate = (a: IQaAnswer): string => formatDate(a.answer_date ?? a.confirmed_at);

const latestAnswer = (answers: IQaAnswer[]): IQaAnswer | null =>
  answers.reduce<IQaAnswer | null>((acc, a) => (acc === null || a.version_no > acc.version_no ? a : acc), null);

/**
 * Плашка «Ответ заказчика» на всю ширину, только для чтения: текст, дата и вложения ответа.
 * Ответы вносит администратор импортом; без ответа — нейтральная плашка «Ответа пока нет».
 */
export const QuestionExpandedAnswer: FC<IQuestionExpandedAnswerProps> = ({
  tenderNumber,
  answers,
  canDeleteAttachment,
  refresh,
}) => {
  const latest = latestAnswer(answers);

  return (
    <section className={`${styles.plate} ${latest ? styles.plateAnswer : styles.plateEmpty}`}>
      <div className={styles.sectionHead}>
        <span className={styles.sectionTitle}>Ответ заказчика</span>
        {latest ? <span className={styles.meta}>{answerDate(latest)}</span> : null}
      </div>

      {latest ? <div className={styles.fullText}>{latest.text}</div> : <span className={styles.meta}>Ответа пока нет</span>}
      {latest && latest.attachments.length > 0 ? (
        <AttachmentList
          tenderNumber={tenderNumber}
          items={latest.attachments}
          canDelete={canDeleteAttachment}
          onDeleted={() => void refresh()}
        />
      ) : null}
    </section>
  );
};
