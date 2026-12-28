import { FC } from 'react';
import { Button } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { useKpCopy } from './hooks/useKpCopy';
import { shortKpUrl } from './kpLinks';
import styles from './kpLinks.module.css';

interface IKpLinkLineProps {
  fileName: string;
  /** Постоянная ссылка файла; undefined — ещё нет. */
  url: string | undefined;
  /** Получить ссылки не удалось. */
  failed: boolean;
  className?: string;
}

/** Строка со ссылкой на файл: адрес (открывается в новой вкладке) и кнопка копирования. */
export const KpLinkLine: FC<IKpLinkLineProps> = ({ fileName, url, failed, className = '' }) => {
  const { copyUrl } = useKpCopy();
  if (!url) {
    return (
      <div className={`${styles.pending} ${className}`}>{failed ? 'Ссылка не получена' : 'Ссылка создаётся…'}</div>
    );
  }
  return (
    <div className={`${styles.line} ${className}`}>
      <a className={styles.link} href={url} target="_blank" rel="noopener noreferrer">
        {shortKpUrl(url)}
      </a>
      <Button
        type="text"
        className={styles.iconBtn}
        icon={<CopyOutlined />}
        onClick={() => copyUrl(url)}
        aria-label={`Копировать ссылку: ${fileName}`}
      >
        <span className={styles.wideOnly}>Копировать ссылку</span>
      </Button>
    </div>
  );
};
