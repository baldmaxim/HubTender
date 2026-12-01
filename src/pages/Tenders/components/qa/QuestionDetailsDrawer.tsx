import { FC } from 'react';
import { Button, Drawer, Tag } from 'antd';
import { ArrowLeftOutlined, CloseOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaMe, IQaQuestionItem, IQaUser } from '../../../../lib/api/tenderQa.types';
import { QuestionPanel } from './QuestionPanel';
import type { QuestionFormMode } from './QuestionForm';
import { QUESTION_STATUS_META } from './statusMeta';
import styles from './qaQuestions.module.css';

export interface IDetailsTarget {
  id: string;
  mode: QuestionFormMode | 'view';
}

interface IQuestionDetailsDrawerProps {
  tenderNumber: string;
  target: IDetailsTarget | null;
  questions: IQaQuestionItem[];
  me: IQaMe;
  users: IQaUser[];
  onClose: () => void;
  onChanged: () => void;
}

/** «Подробнее»: редкие данные вопроса справа (на телефоне — на весь экран). Закрытие окна вопрос не меняет. */
export const QuestionDetailsDrawer: FC<IQuestionDetailsDrawerProps> = ({
  tenderNumber,
  target,
  questions,
  me,
  users,
  onClose,
  onChanged,
}) => {
  const { isMobile } = useIsMobile();
  const question = target ? (questions.find((q) => q.id === target.id) ?? null) : null;
  const meta = question ? QUESTION_STATUS_META[question.status] : null;

  return (
    <Drawer
      open={target !== null}
      onClose={onClose}
      closable={false}
      destroyOnHidden
      placement="right"
      width={isMobile ? '100%' : 640}
      rootClassName={styles.drawerRoot}
      classNames={{ body: styles.drawerBody, header: styles.drawerHeader }}
      title={
        <span className={styles.drawerTitle}>
          {isMobile ? (
            <Button type="text" icon={<ArrowLeftOutlined />} className={styles.iconBtn} aria-label="Назад" onClick={onClose} />
          ) : null}
          <span>{question ? `В-${question.seq}` : 'Вопрос'}</span>
          {meta ? <Tag color={meta.color}>Точный статус: {meta.label}</Tag> : null}
        </span>
      }
      extra={
        <Button
          type="text"
          icon={<CloseOutlined />}
          className={styles.iconBtn}
          aria-label="Закрыть окно"
          onClick={onClose}
        />
      }
    >
      {target ? (
        <QuestionPanel
          key={`${target.id}-${target.mode}`}
          tenderNumber={tenderNumber}
          questionId={target.id}
          me={me}
          users={users}
          questions={questions}
          initialMode={target.mode}
          onChanged={onChanged}
        />
      ) : null}
    </Drawer>
  );
};
