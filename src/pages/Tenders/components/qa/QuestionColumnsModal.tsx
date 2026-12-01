import { FC } from 'react';
import { Button, Checkbox, Modal } from 'antd';
import { OPTIONAL_COLUMNS, type OptionalColumnKey } from './hooks/useQuestionColumns';
import styles from './qaQuestions.module.css';
import formStyles from './qa.module.css';

interface IQuestionColumnsModalProps {
  open: boolean;
  onClose: () => void;
  value: OptionalColumnKey[];
  onChange: (next: OptionalColumnKey[]) => void;
}

/** «⋯ → Настройка колонок»: дополнительные колонки таблицы (на телефоне карточки настройку не учитывают). */
export const QuestionColumnsModal: FC<IQuestionColumnsModalProps> = ({ open, onClose, value, onChange }) => (
  <Modal
    open={open}
    title="Настройка колонок"
    onCancel={onClose}
    footer={
      <Button type="primary" onClick={onClose}>
        Готово
      </Button>
    }
  >
    <div className={`${formStyles.panelScope} ${styles.columnsForm}`}>
      <p className={styles.meta}>Кроме №, вопроса, ответа, решения и статуса:</p>
      <Checkbox.Group
        value={value}
        onChange={(next) => onChange(next as OptionalColumnKey[])}
        options={OPTIONAL_COLUMNS.map((c) => ({ value: c.key, label: c.label }))}
        className={styles.columnsGroup}
      />
    </div>
  </Modal>
);
