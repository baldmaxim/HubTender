import { FC } from 'react';
import { Button, Popconfirm } from 'antd';
import {
  DeleteOutlined,
  DownloadOutlined,
  FileExcelOutlined,
  FileImageOutlined,
  FileOutlined,
  FilePdfOutlined,
  FileWordOutlined,
  FileZipOutlined,
  LoadingOutlined,
  ShareAltOutlined,
} from '@ant-design/icons';
import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { formatDate, formatFileSize } from '../qa/qaFormat';
import { getKpFileKind, kpFileDate, kpFileSource } from './kpFormat';
import type { KpFileKind } from './kpFormat';
import { KpLinkLine } from './KpLinkLine';
import styles from './kp.module.css';
import linkStyles from './kpLinks.module.css';

interface IKpFileRowProps {
  file: ITenderKpFile;
  busy: boolean;
  /** Постоянная ссылка файла; undefined — ещё нет. */
  url: string | undefined;
  linkFailed: boolean;
  onOpen: (file: ITenderKpFile) => void;
  onDownload: (file: ITenderKpFile) => void;
  onShare: (file: ITenderKpFile) => void;
  onDelete: (file: ITenderKpFile) => void;
}

const KIND_ICON: Record<KpFileKind, { icon: typeof FileOutlined; className: string }> = {
  pdf: { icon: FilePdfOutlined, className: styles.iconPdf },
  excel: { icon: FileExcelOutlined, className: styles.iconExcel },
  word: { icon: FileWordOutlined, className: styles.iconWord },
  image: { icon: FileImageOutlined, className: styles.iconMuted },
  archive: { icon: FileZipOutlined, className: styles.iconMuted },
  other: { icon: FileOutlined, className: styles.iconMuted },
};

export const KpFileRow: FC<IKpFileRowProps> = ({ file, busy, url, linkFailed, onOpen, onDownload, onShare, onDelete }) => {
  const { icon: Icon, className } = KIND_ICON[getKpFileKind(file)];
  const source = kpFileSource(file);
  return (
    <div>
      <div className={styles.row}>
        <span className={`${styles.fileIcon} ${className}`} aria-hidden>
          {busy ? <LoadingOutlined /> : <Icon />}
        </span>
        <div className={styles.rowMain}>
          <button type="button" className={styles.fileName} onClick={() => onOpen(file)} disabled={busy}>
            {file.file_name}
          </button>
          <div className={styles.meta}>
            <span>{formatFileSize(file.size_bytes)}</span>
            <span>{formatDate(kpFileDate(file))}</span>
            {source ? <span>{source}</span> : null}
          </div>
        </div>
        <Button
          type="text"
          className={styles.downloadBtn}
          icon={<DownloadOutlined />}
          disabled={busy}
          onClick={() => onDownload(file)}
          aria-label={`Скачать ${file.file_name}`}
        />
        <Button
          type="text"
          className={styles.shareBtn}
          icon={<ShareAltOutlined />}
          disabled={busy}
          onClick={() => onShare(file)}
          aria-label={`Поделиться ${file.file_name}`}
        />
        {file.can_delete ? (
          <Popconfirm
            title="Удалить файл?"
            description={file.file_name}
            okText="Удалить"
            cancelText="Отмена"
            okButtonProps={{ danger: true }}
            onConfirm={() => onDelete(file)}
          >
            <Button
              type="text"
              danger
              className={styles.deleteBtn}
              icon={<DeleteOutlined />}
              disabled={busy}
              aria-label={`Удалить ${file.file_name}`}
            />
          </Popconfirm>
        ) : null}
      </div>
      <KpLinkLine fileName={file.file_name} url={url} failed={linkFailed} className={linkStyles.rowLink} />
    </div>
  );
};
