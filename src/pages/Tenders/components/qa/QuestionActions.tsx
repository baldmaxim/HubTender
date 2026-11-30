import { FC, useState } from 'react';
import { Button, Input, Modal, Space } from 'antd';
import type { QaQuestionAction } from '../../../../lib/api/tenderQa.types';
import { ACTION_LABEL } from './statusMeta';
import styles from './qa.module.css';

interface IQuestionActionsProps {
  actions: QaQuestionAction[];
  busy: boolean;
  onAction: (action: QaQuestionAction, reason?: string) => Promise<void>;
}

const REASON_ACTIONS: QaQuestionAction[] = ['return', 'withdraw'];
const REASON_TITLE: Partial<Record<QaQuestionAction, string>> = {
  return: 'Вернуть в черновик',
  withdraw: 'Снять вопрос',
};
const REASON_LABEL: Partial<Record<QaQuestionAction, string>> = {
  return: 'Причина возврата',
  withdraw: 'Причина снятия',
};

/** Кнопки действий по статусу; return/withdraw — через модалку с обязательной причиной. */
export const QuestionActions: FC<IQuestionActionsProps> = ({ actions, busy, onAction }) => {
  const [reasonFor, setReasonFor] = useState<QaQuestionAction | null>(null);
  const [reason, setReason] = useState('');

  const handleClick = (action: QaQuestionAction) => {
    if (REASON_ACTIONS.includes(action)) {
      setReason('');
      setReasonFor(action);
      return;
    }
    void onAction(action);
  };

  const confirmReason = async () => {
    if (!reasonFor || !reason.trim()) return;
    const action = reasonFor;
    setReasonFor(null);
    await onAction(action, reason.trim());
  };

  if (actions.length === 0) return null;

  return (
    <>
      <Space wrap>
        {actions.map((action) => (
          <Button
            key={action}
            type={action === 'submit' || action === 'approve' ? 'primary' : 'default'}
            danger={action === 'withdraw'}
            disabled={busy}
            onClick={() => handleClick(action)}
          >
            {ACTION_LABEL[action]}
          </Button>
        ))}
      </Space>
      <Modal
        open={reasonFor !== null}
        title={reasonFor ? REASON_TITLE[reasonFor] : ''}
        okText="Подтвердить"
        cancelText="Отмена"
        okButtonProps={{ disabled: !reason.trim() }}
        onOk={() => void confirmReason()}
        onCancel={() => setReasonFor(null)}
        destroyOnHidden
      >
        <div className={styles.drawerScope}>
        <Input.TextArea
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          autoSize={{ minRows: 3, maxRows: 8 }}
          maxLength={2000}
          allowClear
          autoFocus
          placeholder={reasonFor ? `${REASON_LABEL[reasonFor]} (обязательно)` : ''}
        />
        </div>
      </Modal>
    </>
  );
};
