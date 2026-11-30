import { FC } from 'react';
import { Drawer } from 'antd';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaQuestionItem, IQaUser } from '../../../../lib/api/tenderQa.types';
import { useQaCssVars } from './hooks/useQaCssVars';
import { QuestionForm, type IQuestionSubmit } from './QuestionForm';
import type { IQuestionFormValues } from './questionFormUtils';
import styles from './qa.module.css';

interface IQuestionCreateDrawerProps {
  open: boolean;
  title?: string;
  tenderNumber: string;
  users: IQaUser[];
  questions: IQaQuestionItem[];
  initialValues?: Partial<IQuestionFormValues>;
  allowParent?: boolean;
  allowSubmit?: boolean;
  allowDirection?: boolean;
  /** Создание: обычное или из уточнения. */
  onCreate: (payload: IQuestionSubmit) => Promise<IQaQuestionItem>;
  onCreated: () => void;
  onClose: () => void;
}

export const QuestionCreateDrawer: FC<IQuestionCreateDrawerProps> = ({
  open,
  title = 'Новый вопрос',
  tenderNumber,
  users,
  questions,
  initialValues,
  allowParent,
  allowSubmit,
  allowDirection,
  onCreate,
  onCreated,
  onClose,
}) => {
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  return (
    <Drawer
      open={open}
      title={title}
      width={isMobile ? '100%' : 720}
      onClose={onClose}
      destroyOnHidden
      maskClosable={false}
    >
      <div className={styles.drawerScope} style={cssVars}>
        <QuestionForm
          mode="create"
          tenderNumber={tenderNumber}
          base={null}
          initialValues={initialValues}
          users={users}
          questions={questions}
          allowParent={allowParent}
          allowSubmit={allowSubmit}
          allowDirection={allowDirection}
          onSubmit={(payload) => onCreate(payload)}
          onDone={onCreated}
          onCancel={onClose}
        />
      </div>
    </Drawer>
  );
};
