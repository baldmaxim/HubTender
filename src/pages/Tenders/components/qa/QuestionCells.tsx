import { Tag, Tooltip } from 'antd';
import { PaperClipOutlined } from '@ant-design/icons';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { questionRef } from './qaFormat';
import { USER_STATUS_META } from './statusMeta';
import styles from './qaQuestions.module.css';

const dash = <span className={styles.muted}>—</span>;

export const QuestionNumber = ({ q }: { q: IQaQuestionItem }) => (
  <span className={styles.num}>
    В-{q.seq}
    {q.direction === 'incoming' ? <span className={styles.tinyTag}>Доп.</span> : null}
  </span>
);

export const QuestionStatusTag = ({ q }: { q: IQaQuestionItem }) => {
  const meta = USER_STATUS_META[q.status];
  return (
    <Tooltip title={meta.tooltip}>
      <Tag color={meta.color} className={styles.statusTag}>
        {meta.label}
      </Tag>
    </Tooltip>
  );
};

export const DecisionText = ({ q }: { q: IQaQuestionItem }) =>
  q.decision_text ? (
    <span className={styles.clamp}>{q.decision_text}</span>
  ) : q.acknowledged ? (
    <span className={styles.muted}>Принято к сведению</span>
  ) : (
    dash
  );

export const AnswerText = ({ q }: { q: IQaQuestionItem }) =>
  q.last_answer ? <span className={styles.clamp}>{q.last_answer.text}</span> : dash;

/**
 * Ячейка вопроса: раздел мелкой строкой сверху (если колонка «Раздел» не включена), текст, скрепка с числом.
 * В раскрытой строке текст показывается целиком — в раскрытии он не повторяется.
 */
export const QuestionTextCell = ({
  q,
  showRef,
  expanded = false,
}: {
  q: IQaQuestionItem;
  showRef: boolean;
  expanded?: boolean;
}) => {
  const ref = showRef ? questionRef(q) : '';
  return (
    <div className={styles.qCell}>
      {ref ? <div className={styles.refLine}>{ref}</div> : null}
      <div className={styles.qText}>
        <span className={expanded ? styles.fullText : styles.clamp}>{q.text}</span>
        {q.attachments_count > 0 ? (
          <span className={styles.clip} aria-label={`Вложений: ${q.attachments_count}`}>
            <PaperClipOutlined aria-hidden /> {q.attachments_count}
          </span>
        ) : null}
      </div>
    </div>
  );
};

