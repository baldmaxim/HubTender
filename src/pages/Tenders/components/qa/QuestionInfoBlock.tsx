import { FC } from 'react';
import { Alert, Collapse, Descriptions, Tag } from 'antd';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaQuestionCard, IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import { QaLink } from './QaLink';
import { formatDateTime, questionLabel } from './qaFormat';
import styles from './qa.module.css';

interface IQuestionInfoBlockProps {
  card: IQaQuestionCard;
  questions: IQaQuestionItem[];
}

/** Блок «Вопрос»: текст текущей версии, реквизиты, история версий. Всё — текстом. */
export const QuestionInfoBlock: FC<IQuestionInfoBlockProps> = ({ card, questions }) => {
  const { isMobile } = useIsMobile();
  const parent = card.parent_question_id ? questions.find((q) => q.id === card.parent_question_id) : null;
  const items = [
    { label: 'Раздел', value: card.section },
    { label: 'Шифр', value: card.doc_cipher },
    { label: 'Лист', value: card.doc_sheet },
    { label: 'Основание', value: card.basis },
    { label: 'Пояснение для заказчика', value: card.external_note },
    { label: 'Внутренняя заметка', value: card.internal_note },
  ].filter((i) => (i.value ?? '').trim() !== '');

  return (
    <div className={styles.blockBody}>
      {card.status === 'draft' && card.return_reason ? (
        <Alert type="warning" showIcon message="Возвращён в черновик" description={card.return_reason} />
      ) : null}
      {card.status === 'withdrawn' && card.withdraw_reason ? (
        <Alert type="error" showIcon message="Вопрос снят" description={card.withdraw_reason} />
      ) : null}
      {card.needs_review ? (
        <Alert type="info" showIcon message="Требует сверки" description={card.needs_review} />
      ) : null}

      <div className={styles.pre}>{card.text}</div>

      <Descriptions column={1} size="small" layout={isMobile ? 'vertical' : 'horizontal'} colon={false}>
        {items.map((i) => (
          <Descriptions.Item key={i.label} label={i.label}>
            <span className={styles.pre}>{i.value}</span>
          </Descriptions.Item>
        ))}
        {card.doc_link ? (
          <Descriptions.Item label="Ссылка">
            <QaLink url={card.doc_link} />
          </Descriptions.Item>
        ) : null}
        {card.client_position ? (
          <Descriptions.Item label="Позиция Заказчика">
            {card.client_position.position_number} · {card.client_position.work_name}
          </Descriptions.Item>
        ) : null}
        {parent ? (
          <Descriptions.Item label="Исходный вопрос">{questionLabel(parent.seq, parent.text)}</Descriptions.Item>
        ) : null}
        <Descriptions.Item label="Ответственный">
          {card.responsible_name ?? <span className={styles.muted}>не назначен</span>}
        </Descriptions.Item>
        <Descriptions.Item label="Автор">
          {card.author_name ?? <span className={styles.muted}>—</span>}
          <span className={styles.muted}> · {formatDateTime(card.created_at)}</span>
        </Descriptions.Item>
        {card.direction === 'incoming' ? (
          <Descriptions.Item label="Направление">
            <Tag color="purple">Вопрос Заказчика</Tag>
          </Descriptions.Item>
        ) : null}
      </Descriptions>

      {card.versions.length > 1 ? (
        <Collapse
          size="small"
          items={[
            {
              key: 'versions',
              label: `История версий (${card.versions.length}), текущая — ${card.current_version}`,
              children: (
                <ul className={styles.plainList}>
                  {[...card.versions]
                    .sort((a, b) => b.version_no - a.version_no)
                    .map((v) => (
                      <li key={v.id}>
                        <div className={styles.muted}>
                          Версия {v.version_no} · {formatDateTime(v.created_at)}
                          {v.created_by_name ? ` · ${v.created_by_name}` : ''}
                        </div>
                        <div className={styles.pre}>{v.text}</div>
                      </li>
                    ))}
                </ul>
              ),
            },
          ]}
        />
      ) : null}
    </div>
  );
};
