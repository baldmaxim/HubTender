import { FC, useState } from 'react';
import { Alert, App, Button, Modal, Spin } from 'antd';
import { DownloadOutlined } from '@ant-design/icons';
import { fetchKpFileBlob, getKpErrorInfo } from '../../../../lib/api/tenderKp';
import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { useQaCssVars } from '../qa/hooks/useQaCssVars';
import { saveBlobAsFile } from '../qa/qaDownload';
import { useKpPreviewBlob } from './hooks/useKpPreviewBlob';
import { KpSheetPreview } from './KpSheetPreview';
import { previewKind } from './kpFormat';
import styles from './kp.module.css';

interface IKpPreviewModalProps {
  tenderNumber: string;
  /** Файл в предпросмотре; null — окно закрыто, ничего не загружено. */
  file: ITenderKpFile | null;
  onClose: () => void;
}

/** Предпросмотр pdf, картинок и таблиц КП во весь экран; blob живёт, пока окно открыто. */
export const KpPreviewModal: FC<IKpPreviewModalProps> = ({ tenderNumber, file, onClose }) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const state = useKpPreviewBlob(tenderNumber, file);
  const [downloading, setDownloading] = useState(false);
  const kind = file ? previewKind(file.file_name, file.mime) : null;

  const handleDownload = async () => {
    if (!file) return;
    if (state.blob) {
      saveBlobAsFile(state.blob, file.file_name);
      return;
    }
    setDownloading(true);
    try {
      saveBlobAsFile(await fetchKpFileBlob(tenderNumber, file.id, false), file.file_name);
    } catch (err) {
      message.error(getKpErrorInfo(err).message);
    } finally {
      setDownloading(false);
    }
  };

  const renderBody = () => {
    if (!file) return null;
    if (state.status === 'error') {
      return (
        <Alert
          type="error"
          showIcon
          message="Не удалось открыть файл"
          description={state.error}
          action={
            <Button size="small" icon={<DownloadOutlined />} loading={downloading} onClick={() => void handleDownload()}>
              Скачать
            </Button>
          }
        />
      );
    }
    if (state.status !== 'ready' || !state.blob) {
      return (
        <div className={styles.previewCenter}>
          <Spin size="large" />
        </div>
      );
    }
    if (kind === 'sheet') return <KpSheetPreview blob={state.blob} />;
    if (kind === 'image' && state.url) return <img className={styles.previewImage} src={state.url} alt={file.file_name} />;
    if (kind === 'pdf' && state.url) return <iframe className={styles.previewFrame} src={state.url} title={file.file_name} />;
    return null;
  };

  return (
    <Modal
      open={file !== null}
      onCancel={onClose}
      title={file?.file_name}
      className={styles.previewModal}
      rootClassName={styles.modalRoot}
      width="min(1200px, calc(100vw - 16px))"
      centered
      destroyOnClose
      footer={
        <div className={styles.modalFooter}>
          <Button className={styles.btn} onClick={onClose}>
            Закрыть
          </Button>
          <Button
            type="primary"
            className={styles.btn}
            icon={<DownloadOutlined />}
            loading={downloading}
            disabled={!file}
            onClick={() => void handleDownload()}
          >
            Скачать
          </Button>
        </div>
      }
    >
      <div style={cssVars} className={styles.previewBody}>
        {renderBody()}
      </div>
    </Modal>
  );
};
