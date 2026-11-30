import { FC, useRef } from 'react';
import { App, Button, Checkbox } from 'antd';
import { CloseOutlined, PaperClipOutlined } from '@ant-design/icons';
import { MAX_ATTACHMENT_BYTES, formatFileSize } from './qaFormat';
import styles from './qa.module.css';

export interface IQueuedFile {
  key: string;
  file: File;
  external: boolean;
}

interface IAttachmentQueueProps {
  value: IQueuedFile[];
  onChange: (next: IQueuedFile[]) => void;
}

/** Локальная очередь файлов при создании вопроса: загружаются после сохранения записи. */
export const AttachmentQueue: FC<IAttachmentQueueProps> = ({ value, onChange }) => {
  const { message } = App.useApp();
  const inputRef = useRef<HTMLInputElement>(null);

  const handleFiles = (files: FileList | null) => {
    const added: IQueuedFile[] = [];
    Array.from(files ?? []).forEach((file) => {
      if (file.size > MAX_ATTACHMENT_BYTES) {
        message.error(`«${file.name}» больше 15 МБ`);
        return;
      }
      added.push({ key: `${file.name}-${file.size}-${file.lastModified}-${Math.random()}`, file, external: false });
    });
    if (inputRef.current) inputRef.current.value = '';
    if (added.length) onChange([...value, ...added]);
  };

  return (
    <div>
      <input
        ref={inputRef}
        type="file"
        multiple
        className={styles.hiddenInput}
        onChange={(e) => handleFiles(e.target.files)}
      />
      <Button icon={<PaperClipOutlined />} onClick={() => inputRef.current?.click()}>
        Добавить файлы
      </Button>
      <ul className={styles.attachments}>
        {value.map((item) => (
          <li key={item.key} className={styles.attachmentRow}>
            <span className={styles.attachmentName}>
              {item.file.name}
              <span className={styles.muted}> · {formatFileSize(item.file.size)}</span>
            </span>
            <Checkbox
              checked={item.external}
              onChange={(e) =>
                onChange(value.map((v) => (v.key === item.key ? { ...v, external: e.target.checked } : v)))
              }
            >
              Заказчику
            </Checkbox>
            <Button
              icon={<CloseOutlined />}
              aria-label={`Убрать ${item.file.name}`}
              onClick={() => onChange(value.filter((v) => v.key !== item.key))}
            />
          </li>
        ))}
      </ul>
    </div>
  );
};
