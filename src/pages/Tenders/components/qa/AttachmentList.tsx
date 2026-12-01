import { FC, useState } from 'react';
import { App, Button, Image, Popconfirm } from 'antd';
import { DeleteOutlined, DownloadOutlined } from '@ant-design/icons';
import { deleteQaAttachment, getQaErrorInfo } from '../../../../lib/api/tenderQa';
import type { IQaAttachmentMeta } from '../../../../lib/api/tenderQa.types';
import { useQaAttachmentBlobUrl } from './hooks/useQaAttachmentBlob';
import { downloadQaAttachment } from './qaDownload';
import { formatFileSize } from './qaFormat';
import styles from './qa.module.css';

interface IAttachmentImageProps {
  tenderNumber: string;
  id: string;
  alt: string;
}

const AttachmentImage: FC<IAttachmentImageProps> = ({ tenderNumber, id, alt }) => {
  const { url, failed } = useQaAttachmentBlobUrl(tenderNumber, id);
  if (failed) return <span className={styles.muted}>Не удалось загрузить превью</span>;
  if (!url) return <span className={styles.muted}>Загрузка превью…</span>;
  // Миниатюра фиксированного размера; полный размер — по клику (превью antd).
  return <Image src={url} alt={alt} rootClassName={styles.thumbRoot} className={styles.preview} />;
};

interface IAttachmentListProps {
  tenderNumber: string;
  items: IQaAttachmentMeta[];
  /** Можно ли удалять конкретное вложение (по автору загрузки). */
  canDelete?: (createdBy: string | null) => boolean;
  onDeleted?: () => void;
}

/** Вложения: картинки — миниатюры (клик — увеличить), остальное — «Скачать». Имена файлов только текстом. */
export const AttachmentList: FC<IAttachmentListProps> = ({ tenderNumber, items, canDelete, onDeleted }) => {
  const { message } = App.useApp();
  const [busyId, setBusyId] = useState<string | null>(null);

  const handleDownload = async (item: IQaAttachmentMeta) => {
    setBusyId(item.id);
    try {
      await downloadQaAttachment(tenderNumber, item.id, item.file_name);
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setBusyId(null);
    }
  };

  const handleDelete = async (item: IQaAttachmentMeta) => {
    try {
      await deleteQaAttachment(tenderNumber, item.id);
      onDeleted?.();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    }
  };

  if (items.length === 0) return <span className={styles.muted}>Нет вложений</span>;

  return (
    <ul className={styles.attachments}>
      {items.map((item) => (
        <li key={item.id} className={styles.attachment}>
          {item.inline ? <AttachmentImage tenderNumber={tenderNumber} id={item.id} alt={item.file_name} /> : null}
          <div className={styles.attachmentRow}>
            <span className={styles.attachmentName}>
              {item.file_name}
              <span className={styles.muted}> · {formatFileSize(item.size_bytes)}</span>
              {item.is_external ? <span className={styles.muted}> · для заказчика</span> : null}
            </span>
            <Button
              size="middle"
              icon={<DownloadOutlined />}
              loading={busyId === item.id}
              onClick={() => void handleDownload(item)}
            >
              Скачать
            </Button>
            {canDelete?.(item.created_by) ? (
              <Popconfirm
                title="Удалить вложение?"
                okText="Удалить"
                cancelText="Отмена"
                onConfirm={() => handleDelete(item)}
              >
                <Button size="middle" danger icon={<DeleteOutlined />} aria-label={`Удалить ${item.file_name}`} />
              </Popconfirm>
            ) : null}
          </div>
        </li>
      ))}
    </ul>
  );
};
