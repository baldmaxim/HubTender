import { FC, useRef } from 'react';
import { App, Button, Checkbox } from 'antd';
import { CloseOutlined, PaperClipOutlined } from '@ant-design/icons';
import { QueueThumb } from './QueueThumb';
import { appendQueued, type IQueuedFile } from './qaFiles';
import { formatFileSize } from './qaFormat';
import styles from './qa.module.css';
import qStyles from './qaQuestions.module.css';

export type { IQueuedFile };

interface IAttachmentQueueProps {
  value: IQueuedFile[];
  onChange: (next: IQueuedFile[]) => void;
  /** list — список с флагом «Заказчику» (форма вопроса); thumbs — скрепка и миниатюры (строка добавления, ответ). */
  variant?: 'list' | 'thumbs';
  /** Флаг «Передать заказчику» у новых файлов. */
  external?: boolean;
  disabled?: boolean;
}

/** Локальная очередь файлов при создании записи: загружаются после её сохранения. */
export const AttachmentQueue: FC<IAttachmentQueueProps> = ({
  value,
  onChange,
  variant = 'list',
  external = false,
  disabled = false,
}) => {
  const { message } = App.useApp();
  const inputRef = useRef<HTMLInputElement>(null);

  const handleFiles = (files: FileList | null) => {
    const next = appendQueued(value, Array.from(files ?? []), external, (text) => message.error(text));
    if (inputRef.current) inputRef.current.value = '';
    if (next !== value) onChange(next);
  };

  const input = (
    <input
      ref={inputRef}
      type="file"
      multiple
      className={styles.hiddenInput}
      onChange={(e) => handleFiles(e.target.files)}
    />
  );

  if (variant === 'thumbs') {
    return (
      <div className={qStyles.queueRow}>
        {input}
        <Button
          icon={<PaperClipOutlined />}
          disabled={disabled}
          aria-label="Прикрепить файл"
          onClick={() => inputRef.current?.click()}
        >
          Файл
        </Button>
        {value.length ? (
          <ul className={qStyles.thumbs}>
            {value.map((item) => (
              <QueueThumb key={item.key} item={item} onRemove={() => onChange(value.filter((v) => v.key !== item.key))} />
            ))}
          </ul>
        ) : null}
      </div>
    );
  }

  return (
    <div>
      {input}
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
