import { FC } from 'react';
import { Tag } from 'antd';
import type { IQaAnswer, IQaAnswerSource } from '../../../../lib/api/tenderQa.types';
import { AttachmentList } from './AttachmentList';
import { QaLink } from './QaLink';
import { formatDate, formatDateTime } from './qaFormat';
import { ANSWER_KIND_LABEL, SOURCE_KIND_LABEL } from './statusMeta';
import styles from './qa.module.css';

const SourceLine: FC<{ source: IQaAnswerSource }> = ({ source }) => {
  const parts: string[] = [SOURCE_KIND_LABEL[source.kind] ?? source.kind];
  if (source.file_name) parts.push(source.file_name);
  if (source.sheet) parts.push(`лист «${source.sheet}»`);
  if (source.locator) parts.push(source.locator);
  if (source.email_from) parts.push(`от ${source.email_from}`);
  if (source.email_date) parts.push(formatDate(source.email_date));
  return (
    <li>
      <span>{parts.join(' · ')}</span>
      {source.email_link ? (
        <>
          {' · '}
          <QaLink url={source.email_link} label="оригинал письма" />
        </>
      ) : null}
      {source.fragment ? <div className={`${styles.pre} ${styles.muted}`}>{source.fragment}</div> : null}
    </li>
  );
};

interface IQuestionAnswersBlockProps {
  tenderNumber: string;
  answers: IQaAnswer[];
  canDeleteAttachment: (createdBy: string | null) => boolean;
  onChanged: () => void;
}

/** «Официальные ответы»: версии, источники со ссылками, картинки-превью. Текст — без HTML. */
export const QuestionAnswersBlock: FC<IQuestionAnswersBlockProps> = ({
  tenderNumber,
  answers,
  canDeleteAttachment,
  onChanged,
}) => {
  if (answers.length === 0) return <span className={styles.muted}>Официальных ответов пока нет</span>;
  const sorted = [...answers].sort((a, b) => b.version_no - a.version_no);
  return (
    <ul className={styles.plainList}>
      {sorted.map((a, idx) => (
        <li key={a.id} className={styles.answer}>
          <div className={styles.answerHead}>
            <Tag color={a.kind === 'partial' ? 'orange' : 'green'}>{ANSWER_KIND_LABEL[a.kind] ?? a.kind}</Tag>
            <span>Версия ответа {a.version_no}</span>
            {idx === 0 ? <Tag>актуальный</Tag> : null}
            <span className={styles.muted}>
              {a.answer_date ? `от ${formatDate(a.answer_date)} · ` : ''}
              подтверждён {formatDateTime(a.confirmed_at)}
              {a.confirmed_by_name ? `, ${a.confirmed_by_name}` : ''}
            </span>
          </div>
          <div className={styles.pre}>{a.text}</div>
          {a.sources?.length ? (
            <ul className={styles.sources}>
              {a.sources.map((s) => (
                <SourceLine key={`${s.source_id}-${s.locator}`} source={s} />
              ))}
            </ul>
          ) : null}
          {a.attachments?.length ? (
            <AttachmentList
              tenderNumber={tenderNumber}
              items={a.attachments}
              canDelete={canDeleteAttachment}
              onDeleted={onChanged}
            />
          ) : null}
        </li>
      ))}
    </ul>
  );
};
