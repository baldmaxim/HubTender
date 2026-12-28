import { FC } from 'react';
import { Button } from 'antd';
import {
  CheckCircleFilled,
  CloseCircleFilled,
  CloseOutlined,
  CopyOutlined,
  LoadingOutlined,
} from '@ant-design/icons';
import { formatFileSize } from '../qa/qaFormat';
import { useKpCopy } from './hooks/useKpCopy';
import type { IKpQueueItem, KpUploadStatus } from './hooks/useKpUploadQueue';
import { folderLabel, groupKpFiles } from './kpFormat';
import { KpLinkLine } from './KpLinkLine';
import { kpSectionText } from './kpLinks';
import type { KpLinkMap } from './kpLinks';
import styles from './kp.module.css';
import linkStyles from './kpLinks.module.css';

interface IKpUploadQueueListProps {
  items: IKpQueueItem[];
  running: boolean;
  onRemove: (key: string) => void;
  links: KpLinkMap;
  linksFailed: boolean;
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

export const KpUploadQueueList: FC<IKpUploadQueueListProps> = ({ items, running, onRemove, links, linksFailed }) => {
  const { copyBlock } = useKpCopy();
  const sections = groupKpFiles(items.flatMap((it) => (it.uploaded ? [it.uploaded] : [])));
  return (
    <>
      {sections.length > 0 ? (
        <div className={linkStyles.sectionButtons}>
          {sections.map((g) => (
            <Button
              key={g.folder}
              className={linkStyles.sectionBtn}
              icon={<CopyOutlined />}
              disabled={!g.files.some((f) => links.has(f.id))}
              onClick={() => copyBlock(kpSectionText(g.files, links))}
            >
              Скопировать ссылки: {folderLabel(g.folder)} ({g.files.length})
            </Button>
          ))}
        </div>
      ) : null}
      <ul className={styles.queue}>
        {items.map((it) => (
          <li key={it.key} className={styles.queueItem}>
            <div className={styles.queueMain}>
              <span className={styles.queueName}>{it.file.name}</span>
              <span className={styles.queueMeta}>
                {formatFileSize(it.file.size)} · <StatusIcon status={it.status} /> {STATUS_TEXT[it.status]}
                {it.status === 'error' && it.error ? `: ${it.error}` : ''}
              </span>
              {it.uploaded ? (
                <KpLinkLine fileName={it.uploaded.file_name} url={links.get(it.uploaded.id)} failed={linksFailed} />
              ) : null}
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
    </>
  );
};
