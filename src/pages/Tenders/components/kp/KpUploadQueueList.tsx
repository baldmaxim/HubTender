import { FC } from 'react';
import { Button } from 'antd';
import { CheckCircleFilled, CloseCircleFilled, CloseOutlined, LoadingOutlined } from '@ant-design/icons';
import { formatFileSize } from '../qa/qaFormat';
import type { IKpQueueItem, KpUploadStatus } from './hooks/useKpUploadQueue';
import styles from './kp.module.css';

interface IKpUploadQueueListProps {
  items: IKpQueueItem[];
  running: boolean;
  onRemove: (key: string) => void;
}

const STATUS_TEXT: Record<KpUploadStatus, string> = {
  pending: 'ожидает',
  uploading: 'загружается',
  done: 'готово',
  error: 'ошибка',
};

const StatusIcon: FC<{ status: KpUploadStatus }> = ({ status }) => {
  if (status === 'uploading') return <LoadingOutlined />;
  if (status === 'done') return <CheckCircleFilled className={styles.okIcon} />;
  if (status === 'error') return <CloseCircleFilled className={styles.errIcon} />;
  return null;
};

export const KpUploadQueueList: FC<IKpUploadQueueListProps> = ({ items, running, onRemove }) => (
  <ul className={styles.queue}>
    {items.map((it) => (
      <li key={it.key} className={styles.queueItem}>
        <div className={styles.queueMain}>
          <span className={styles.queueName}>{it.file.name}</span>
          <span className={styles.queueMeta}>
            {formatFileSize(it.file.size)} · <StatusIcon status={it.status} /> {STATUS_TEXT[it.status]}
            {it.status === 'error' && it.error ? `: ${it.error}` : ''}
          </span>
        </div>
        {it.status !== 'uploading' && it.status !== 'done' ? (
          <Button
            type="text"
            className={styles.queueRemove}
            icon={<CloseOutlined />}
            disabled={running}
            onClick={() => onRemove(it.key)}
            aria-label={`Убрать ${it.file.name}`}
          />
        ) : null}
      </li>
    ))}
  </ul>
);
