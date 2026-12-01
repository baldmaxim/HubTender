import { FC, useState } from 'react';
import { Button, Dropdown, Input, Modal } from 'antd';
import type { MenuProps } from 'antd';
import { MoreOutlined } from '@ant-design/icons';
import type { IQaQuestion, QaQuestionAction } from '../../../../lib/api/tenderQa.types';
import type { IQuestionPermissions } from './questionRules';
import { ACTION_MENU_LABEL } from './statusMeta';
import type { QuestionFormMode } from './QuestionForm';
import styles from './qaQuestions.module.css';
import formStyles from './qa.module.css';

interface IQuestionActionsProps {
  question: Pick<IQaQuestion, 'id' | 'seq'>;
  perms: IQuestionPermissions;
  onAction: (action: QaQuestionAction, reason?: string) => Promise<void>;
  /** «Подробнее» / правка полей / новая версия — открывают Drawer. */
  onDetails: (mode: QuestionFormMode | 'view') => void;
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

/** Меню «…» строки вопроса: «Подробнее», правка, статусные действия; return/withdraw — через модалку с причиной. */
export const QuestionActions: FC<IQuestionActionsProps> = ({ question, perms, onAction, onDetails }) => {
  const [reasonFor, setReasonFor] = useState<QaQuestionAction | null>(null);
  const [reason, setReason] = useState('');

  const handleAction = (action: QaQuestionAction) => {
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

  const items: MenuProps['items'] = [
    { key: 'details', label: 'Подробнее', onClick: () => onDetails('view') },
    ...(perms.canNewVersion
      ? [{ key: 'version', label: 'Уточнить вопрос (новая версия)', onClick: () => onDetails('version') }]
      : []),
    ...(perms.canEdit ? [{ key: 'edit', label: 'Редактировать поля', onClick: () => onDetails('edit') }] : []),
    ...(perms.actions.length ? [{ type: 'divider' as const }] : []),
    ...perms.actions.map((action) => ({
      key: action,
      label: ACTION_MENU_LABEL[action],
      danger: action === 'withdraw',
      onClick: () => handleAction(action),
    })),
  ];

  // Клики по меню и модалке (порталы всплывают по дереву React) не должны раскрывать/сворачивать строку.
  return (
    <div onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      <Dropdown menu={{ items }} trigger={['click']} placement="bottomRight" overlayClassName={styles.menuPopup}>
        <Button
          type="text"
          icon={<MoreOutlined />}
          className={styles.iconBtn}
          aria-label={`Действия с вопросом В-${question.seq}`}
        />
      </Dropdown>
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
        <div className={formStyles.panelScope}>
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
    </div>
  );
};
