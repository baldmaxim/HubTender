import { FC, RefObject, useRef, useState } from 'react';
import { App, Button, Checkbox } from 'antd';
import { PaperClipOutlined } from '@ant-design/icons';
import { getQaErrorInfo, uploadQaAttachment } from '../../../../lib/api/tenderQa';
import type { QaAttachmentOwner } from '../../../../lib/api/tenderQa.types';
import { usePasteFiles } from './hooks/usePasteFiles';
import { MAX_ATTACHMENT_BYTES } from './qaFormat';
import styles from './qa.module.css';

interface IAttachmentUploadProps {
  tenderNumber: string;
  ownerType: QaAttachmentOwner;
  ownerId: string;
  /** Показывать «Передать заказчику» (только вложения вопросов). */
  showExternal?: boolean;
  /** Контейнер, в котором Ctrl+V добавляет файл/скриншот; без него вставка выключена. */
  pasteScopeRef?: RefObject<HTMLElement>;
  onUploaded: () => void;
}

/** Кнопка загрузки файла (≤ 15 МБ) к существующей записи; Ctrl+V — вставка файла и скриншота. */
export const AttachmentUpload: FC<IAttachmentUploadProps> = ({
  tenderNumber,
  ownerType,
  ownerId,
  showExternal = false,
  pasteScopeRef,
  onUploaded,
}) => {
  const { message } = App.useApp();
  const inputRef = useRef<HTMLInputElement>(null);
  const fallbackRef = useRef<HTMLDivElement>(null);
  const [external, setExternal] = useState(false);
  const [busy, setBusy] = useState(false);

  const uploadFiles = async (files: File[]) => {
    setBusy(true);
    let uploaded = 0;
    for (const file of files) {
      try {
        await uploadQaAttachment(tenderNumber, { ownerType, ownerId, isExternal: external, file });
        uploaded += 1;
      } catch (err) {
        message.error(getQaErrorInfo(err).message);
      }
    }
    setBusy(false);
    if (uploaded > 0) onUploaded();
  };

  usePasteFiles(pasteScopeRef ?? fallbackRef, (files) => void uploadFiles(files), { enabled: pasteScopeRef !== undefined });

  const handleFiles = (files: FileList | null) => {
    const file = files?.[0];
    if (inputRef.current) inputRef.current.value = '';
    if (!file) return;
    if (file.size > MAX_ATTACHMENT_BYTES) {
      message.error('Файл больше 15 МБ');
      return;
    }
    void uploadFiles([file]);
  };

  return (
    <div ref={fallbackRef} className={styles.uploadRow}>
      <input
        ref={inputRef}
        type="file"
        className={styles.hiddenInput}
        onChange={(e) => handleFiles(e.target.files)}
      />
      <Button icon={<PaperClipOutlined />} loading={busy} onClick={() => inputRef.current?.click()}>
        Добавить файл
      </Button>
      {showExternal ? (
        <Checkbox checked={external} onChange={(e) => setExternal(e.target.checked)}>
          Передать заказчику
        </Checkbox>
      ) : null}
      {pasteScopeRef ? <span className={styles.muted}>или Ctrl+V — вставить скриншот</span> : null}
    </div>
  );
};
