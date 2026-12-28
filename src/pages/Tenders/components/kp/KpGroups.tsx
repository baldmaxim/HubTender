import { FC, useMemo, useState } from 'react';
import type { SyntheticEvent } from 'react';
import { Button, Collapse } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { KpFileRow } from './KpFileRow';
import { useKpCopy } from './hooks/useKpCopy';
import { folderLabel, groupKpFiles } from './kpFormat';
import { kpSectionText } from './kpLinks';
import type { KpLinkMap } from './kpLinks';
import styles from './kp.module.css';
import linkStyles from './kpLinks.module.css';

interface IKpGroupsProps {
  /** Файлы, видимые после поиска. */
  files: ITenderKpFile[];
  /** Все файлы тендера: «Скопировать ссылки» берёт раздел целиком. */
  allFiles: ITenderKpFile[];
  links: KpLinkMap;
  linksFailed: boolean;
  busyId: string | null;
  onOpen: (file: ITenderKpFile) => void;
  onDownload: (file: ITenderKpFile) => void;
  onShare: (file: ITenderKpFile) => void;
  onDelete: (file: ITenderKpFile) => void;
  /** Раздел под курсором при перетаскивании файлов; null — не над группой. */
  dropFolder?: string | null;
}

/** Файлы по разделам: сворачиваемые группы, по умолчанию раскрыты. */
/** Нажатие на кнопку в заголовке не должно сворачивать группу (и мышью, и клавиатурой). */
const stopHeader = (e: SyntheticEvent) => e.stopPropagation();

export const KpGroups: FC<IKpGroupsProps> = ({
  files,
  allFiles,
  links,
  linksFailed,
  busyId,
  onOpen,
  onDownload,
  onShare,
  onDelete,
  dropFolder = null,
}) => {
  const { copyBlock } = useKpCopy();
  const groups = useMemo(() => groupKpFiles(files), [files]);
  const sections = useMemo(() => new Map(groupKpFiles(allFiles).map((g) => [g.folder, g.files])), [allFiles]);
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
    extra: (
      <span onClick={stopHeader} onKeyDown={stopHeader}>
        <Button
          type="text"
          className={`${linkStyles.iconBtn} ${linkStyles.groupBtn}`}
          icon={<CopyOutlined />}
          disabled={!(sections.get(g.folder) ?? []).some((f) => links.has(f.id))}
          onClick={() => copyBlock(kpSectionText(sections.get(g.folder) ?? [], links))}
          aria-label={`Скопировать ссылки раздела ${folderLabel(g.folder)}`}
        >
          <span className={linkStyles.wideOnly}>Скопировать ссылки</span>
        </Button>
      </span>
    ),
    children: g.files.map((f) => (
      <KpFileRow
        key={f.id}
        file={f}
        busy={busyId === f.id}
        url={links.get(f.id)}
        linkFailed={linksFailed}
        onOpen={onOpen}
        onDownload={onDownload}
        onShare={onShare}
        onDelete={onDelete}
      />
    )),
  }));

  return (
    <Collapse
      className={`${styles.collapse} ${linkStyles.groups}`}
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
