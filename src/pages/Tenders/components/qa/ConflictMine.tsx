import { FC } from 'react';
import { Alert, App, Button } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { copyText } from './qaFormat';
import styles from './qa.module.css';

interface IConflictMineProps {
  /** Что пользователь успел ввести (подписанные поля одним текстом). */
  text: string;
  onDismiss: () => void;
}

/** Блок «Ваш вариант» после конфликта версий (QA_CONFLICT): текст можно скопировать. */
export const ConflictMine: FC<IConflictMineProps> = ({ text, onDismiss }) => {
  const { message } = App.useApp();

  const handleCopy = async () => {
    if (await copyText(text)) message.success('Скопировано');
    else message.error('Не удалось скопировать');
  };

  return (
    <Alert
      type="warning"
      showIcon
      closable
      onClose={onDismiss}
      message="Ваш вариант"
      description={
        <div className={styles.mine}>
          <div className={styles.pre}>{text}</div>
          <Button size="middle" icon={<CopyOutlined />} onClick={() => void handleCopy()}>
            Копировать
          </Button>
        </div>
      }
    />
  );
};
