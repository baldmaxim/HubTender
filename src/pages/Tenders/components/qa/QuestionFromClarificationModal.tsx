import { FC, useRef } from 'react';
import { Modal } from 'antd';
import { createQaQuestionFromClarification } from '../../../../lib/api/tenderQa';
import type { IQaClarification, IQaQuestionItem, IQaUser } from '../../../../lib/api/tenderQa.types';
import { useQaCssVars } from './hooks/useQaCssVars';
import { QuestionForm } from './QuestionForm';
import styles from './qa.module.css';
import pageStyles from './qaPage.module.css';

interface IQuestionFromClarificationModalProps {
  open: boolean;
  tenderNumber: string;
  clarification: IQaClarification;
  users: IQaUser[];
  questions: IQaQuestionItem[];
  /** Вопрос создан и связан; передаётся обновлённое уточнение. */
  onCreated: (clarification: IQaClarification) => void;
  onClose: () => void;
}

/** «Создать связанный вопрос» из карточки уточнения: форма вопроса в окне (черновик, раздел и ответственный — из уточнения). */
export const QuestionFromClarificationModal: FC<IQuestionFromClarificationModalProps> = ({
  open,
  tenderNumber,
  clarification,
  users,
  questions,
  onCreated,
  onClose,
}) => {
  const cssVars = useQaCssVars();
  // QuestionForm сообщает об успехе без данных — обновлённое уточнение запоминаем из ответа сервера.
  const updatedRef = useRef<IQaClarification | null>(null);
  return (
    <Modal
      open={open}
      title={`Вопрос по уточнению У-${clarification.seq}`}
      footer={null}
      onCancel={onClose}
      width="min(720px, 100vw)"
      maskClosable={false}
      destroyOnHidden
      classNames={{ body: pageStyles.modalBody }}
    >
      <div className={styles.panelScope} style={cssVars}>
        <QuestionForm
          mode="create"
          tenderNumber={tenderNumber}
          base={null}
          initialValues={{ section: clarification.section, responsible_id: clarification.responsible_id }}
          users={users}
          questions={questions}
          allowParent={false}
          allowSubmit={false}
          onSubmit={async ({ fields }) => {
            const res = await createQaQuestionFromClarification(tenderNumber, clarification.id, {
              ...fields,
              text: fields.text ?? '',
            });
            updatedRef.current = res.clarification;
            return res.question;
          }}
          onDone={() => {
            if (updatedRef.current) onCreated(updatedRef.current);
          }}
          onCancel={onClose}
        />
      </div>
    </Modal>
  );
};
