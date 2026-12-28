import { FC, useEffect, useMemo, useRef, useState } from 'react';
import type { CSSProperties } from 'react';
import { App, AutoComplete, Button, Modal, Upload } from 'antd';
import { InboxOutlined } from '@ant-design/icons';
import { useQaCssVars } from '../qa/hooks/useQaCssVars';
import { filesFromClipboard } from '../qa/qaFiles';
import { useKpUploadQueue } from './hooks/useKpUploadQueue';
import { KpUploadQueueList } from './KpUploadQueueList';
import { kpFolderOptions, MAX_KP_FILE_BYTES, NO_FOLDER_LABEL } from './kpFormat';
import type { KpLinkMap } from './kpLinks';
import styles from './kp.module.css';

interface IKpUploadModalProps {
  open: boolean;
  tenderNumber: string;
  /** Разделы, которые уже есть у тендера (подсказки). */
  folders: string[];
  /** Постоянные ссылки файлов тендера (для уже загруженных). */
  links: KpLinkMap;
  linksFailed: boolean;
  onClose: () => void;
  /** Вызывается после завершения загрузки, если хотя бы один файл ушёл. */
  onUploaded: () => void;
}

export const KpUploadModal: FC<IKpUploadModalProps> = ({
  open,
  tenderNumber,
  folders,
  links,
  linksFailed,
  onClose,
  onUploaded,
}) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const queue = useKpUploadQueue();
  const [folder, setFolder] = useState('');

  const options = useMemo(() => kpFolderOptions(folders).map((f) => ({ value: f })), [folders]);

  const addFiles = (files: File[]) => {
    const accepted = files.filter((f) => f.size <= MAX_KP_FILE_BYTES);
    files
      .filter((f) => f.size > MAX_KP_FILE_BYTES)
      .forEach((f) => message.error(`«${f.name}» больше 300 МБ`));
    if (accepted.length > 0) queue.add(accepted);
  };

  // Ctrl+V: файлы из буфера попадают в очередь, пока окно открыто и загрузка не идёт.
  const addRef = useRef(addFiles);
  addRef.current = addFiles;
  useEffect(() => {
    if (!open || queue.running) return undefined;
    const onPaste = (e: ClipboardEvent) => {
      const files = filesFromClipboard(e.clipboardData);
      if (files.length === 0) return;
      e.preventDefault();
      addRef.current(files);
    };
    document.addEventListener('paste', onPaste);
    return () => document.removeEventListener('paste', onPaste);
  }, [open, queue.running, addRef]);

  // Закрытие окна — сброс очереди и раздела.
  const { reset } = queue;
  useEffect(() => {
    if (!open) {
      reset();
      setFolder('');
    }
  }, [open, reset]);

  const waiting = queue.items.filter((i) => i.status === 'pending' || i.status === 'error').length;

  const handleUpload = async () => {
    const ok = await queue.start(tenderNumber, folder.trim());
    if (ok > 0) onUploaded();
  };

  const modalStyle: CSSProperties = cssVars;

  return (
    <Modal
      open={open}
      onCancel={() => {
        if (!queue.running) onClose();
      }}
      title="Загрузить КП"
      className={styles.uploadModal}
      rootClassName={styles.modalRoot}
      maskClosable={false}
      keyboard={!queue.running}
      destroyOnClose
      footer={
        <div className={styles.modalFooter}>
          <Button className={styles.btn} onClick={onClose} disabled={queue.running}>
            Закрыть
          </Button>
          <Button
            type="primary"
            className={styles.btn}
            loading={queue.running}
            disabled={waiting === 0}
            onClick={() => void handleUpload()}
          >
            Загрузить{waiting > 0 ? ` (${waiting})` : ''}
          </Button>
        </div>
      }
    >
      <div style={modalStyle} className={styles.uploadBody}>
        <label className={styles.fieldLabel} htmlFor="kp-folder">
          Тип затрат (раздел)
        </label>
        <AutoComplete
          id="kp-folder"
          className={styles.folderInput}
          value={folder}
          options={options}
          onChange={(v: string) => setFolder(v)}
          placeholder={`${NO_FOLDER_LABEL} — или например «Механика», «14-15/Кровля»`}
          allowClear
          disabled={queue.running}
          filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
        />
        <Upload.Dragger
          multiple
          showUploadList={false}
          disabled={queue.running}
          beforeUpload={(first, fileList) => {
            // beforeUpload вызывается для каждого файла; добавляем пачку один раз — с первого.
            if (first === fileList[0]) addFiles(fileList);
            return false;
          }}
          className={styles.dragger}
        >
          <p className="ant-upload-drag-icon">
            <InboxOutlined />
          </p>
          <p className="ant-upload-text">Перетащите файлы или нажмите для выбора</p>
          <p className="ant-upload-hint">Можно вставить из буфера (Ctrl+V). До 300 МБ на файл.</p>
        </Upload.Dragger>
        {queue.items.length > 0 ? (
          <KpUploadQueueList
            items={queue.items}
            running={queue.running}
            onRemove={queue.remove}
            links={links}
            linksFailed={linksFailed}
          />
        ) : null}
      </div>
    </Modal>
  );
};
