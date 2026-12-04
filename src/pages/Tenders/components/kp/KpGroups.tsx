import { FC, useMemo, useState } from 'react';
import { Collapse } from 'antd';
import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { KpFileRow } from './KpFileRow';
import { folderLabel, groupKpFiles } from './kpFormat';
import styles from './kp.module.css';

interface IKpGroupsProps {
  files: ITenderKpFile[];
  busyId: string | null;
  onOpen: (file: ITenderKpFile) => void;
  onDownload: (file: ITenderKpFile) => void;
  onShare: (file: ITenderKpFile) => void;
  onDelete: (file: ITenderKpFile) => void;
  /** Раздел под курсором при перетаскивании файлов; null — не над группой. */
  dropFolder?: string | null;
}

/** Файлы по разделам: сворачиваемые группы, по умолчанию раскрыты. */
export const KpGroups: FC<IKpGroupsProps> = ({ files, busyId, onOpen, onDownload, onShare, onDelete, dropFolder = null }) => {
  const groups = useMemo(() => groupKpFiles(files), [files]);
  const [closed, setClosed] = useState<string[]>([]);
  const allKeys = groups.map((g) => g.folder);
  const activeKeys = allKeys.filter((k) => !closed.includes(k));

  const items = groups.map((g) => ({
    key: g.folder,
    className: dropFolder === g.folder ? styles.groupDrop : undefined,
    ...{ 'data-kp-folder': g.folder },
    label: (
      <span className={styles.groupHead}>
        <span className={styles.groupTitle}>{folderLabel(g.folder)}</span>
        <span className={styles.groupCount}>{g.files.length}</span>
      </span>
    ),
    children: g.files.map((f) => (
      <KpFileRow
        key={f.id}
        file={f}
        busy={busyId === f.id}
        onOpen={onOpen}
        onDownload={onDownload}
        onShare={onShare}
        onDelete={onDelete}
      />
    )),
  }));

  return (
    <Collapse
      className={styles.collapse}
      size="small"
      activeKey={activeKeys}
      onChange={(keys) => {
        const open = Array.isArray(keys) ? keys : [keys];
        setClosed(allKeys.filter((k) => !open.includes(k)));
      }}
      items={items}
    />
  );
};
