import { FC, useRef, useState } from 'react';
import { App, Button, Checkbox } from 'antd';
import { PaperClipOutlined } from '@ant-design/icons';
import { getQaErrorInfo, uploadQaAttachment } from '../../../../lib/api/tenderQa';
import type { QaAttachmentOwner } from '../../../../lib/api/tenderQa.types';
import { MAX_ATTACHMENT_BYTES } from './qaFormat';
import styles from './qa.module.css';

interface IAttachmentUploadProps {
  tenderNumber: string;
  ownerType: QaAttachmentOwner;
  ownerId: string;
  /** Показывать «Передать заказчику» (только вложения вопросов). */
  showExternal?: boolean;
  onUploaded: () => void;
}

/** Кнопка загрузки файла (≤ 15 МБ) к существующей записи. */
export const AttachmentUpload: FC<IAttachmentUploadProps> = ({
  tenderNumber,
  ownerType,
  ownerId,
  showExternal = false,
  onUploaded,
}) => {
  const { message } = App.useApp();
  const inputRef = useRef<HTMLInputElement>(null);
  const [external, setExternal] = useState(false);
  const [busy, setBusy] = useState(false);

  const handleFiles = async (files: FileList | null) => {
    const file = files?.[0];
    if (inputRef.current) inputRef.current.value = '';
    if (!file) return;
    if (file.size > MAX_ATTACHMENT_BYTES) {
      message.error('Файл больше 15 МБ');
      return;
    }
    setBusy(true);
    try {
      await uploadQaAttachment(tenderNumber, { ownerType, ownerId, isExternal: external, file });
      onUploaded();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={styles.uploadRow}>
      <input
        ref={inputRef}
        type="file"
        className={styles.hiddenInput}
        onChange={(e) => void handleFiles(e.target.files)}
      />
      <Button icon={<PaperClipOutlined />} loading={busy} onClick={() => inputRef.current?.click()}>
        Добавить файл
      </Button>
      {showExternal ? (
        <Checkbox checked={external} onChange={(e) => setExternal(e.target.checked)}>
          Передать заказчику
        </Checkbox>
      ) : null}
    </div>
  );
};
