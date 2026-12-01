import { FC, useEffect, useState } from 'react';
import { CloseOutlined, FileOutlined } from '@ant-design/icons';
import type { IQueuedFile } from './qaFiles';
import styles from './qaQuestions.module.css';

interface IQueueThumbProps {
  item: IQueuedFile;
  onRemove: () => void;
}

/** Миниатюра файла в очереди: картинка (object URL освобождается) или чип с иконкой. */
export const QueueThumb: FC<IQueueThumbProps> = ({ item, onRemove }) => {
  const [url, setUrl] = useState<string | null>(null);
  const isImage = item.file.type.startsWith('image/');

  useEffect(() => {
    if (!isImage) return undefined;
    const objectUrl = URL.createObjectURL(item.file);
    setUrl(objectUrl);
    return () => URL.revokeObjectURL(objectUrl);
  }, [item.file, isImage]);

  return (
    <li className={styles.thumb} title={item.file.name}>
      {isImage && url ? (
        <img src={url} alt={item.file.name} className={styles.thumbImg} />
      ) : (
        <span className={styles.thumbFile}>
          <FileOutlined aria-hidden />
          <span className={styles.thumbName}>{item.file.name}</span>
        </span>
      )}
      <button type="button" className={styles.thumbRemove} aria-label={`Убрать ${item.file.name}`} onClick={onRemove}>
        <CloseOutlined aria-hidden />
      </button>
    </li>
  );
};
