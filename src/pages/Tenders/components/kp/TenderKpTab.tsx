import { FC, useCallback, useMemo, useState } from 'react';
import { Alert, Button, Empty, Input, Skeleton } from 'antd';
import { CopyOutlined, UploadOutlined } from '@ant-design/icons';
import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { useQaCssVars } from '../qa/hooks/useQaCssVars';
import { useTenderKpFiles } from './hooks/useTenderKpFiles';
import { useKpFileActions } from './hooks/useKpFileActions';
import { useKpDropZone } from './hooks/useKpDropZone';
import { useKpUploadQueue } from './hooks/useKpUploadQueue';
import { useKpCopy } from './hooks/useKpCopy';
import { KpGroups } from './KpGroups';
import { KpPreviewModal } from './KpPreviewModal';
import { KpShareModal } from './KpShareModal';
import { KpUploadQueueList } from './KpUploadQueueList';
import { KpUploadModal } from './KpUploadModal';
import { filterKpFiles, folderLabel, formatTotalSize, pluralFiles } from './kpFormat';
import { kpAllSectionsText } from './kpLinks';
import styles from './kp.module.css';
import linkStyles from './kpLinks.module.css';

interface ITenderKpTabProps {
  /** Номер тендера из карточки; пусто — раздел недоступен. */
  tenderNumber: string | null;
}

/** Вкладка «КП» карточки тендера: файлы коммерческих предложений по разделам. Данные грузятся при монтировании. */
export const TenderKpTab: FC<ITenderKpTabProps> = ({ tenderNumber }) => {
  const cssVars = useQaCssVars();
  const kp = useTenderKpFiles(tenderNumber);
  const [query, setQuery] = useState('');
  const [uploadOpen, setUploadOpen] = useState(false);
  const [shareFile, setShareFile] = useState<ITenderKpFile | null>(null);
  const actions = useKpFileActions(tenderNumber ?? '', kp.reload);
  const dropQueue = useKpUploadQueue();
  const canUpload = kp.data?.can_upload === true;
  const { copyBlock } = useKpCopy();
  const linksFailed = kp.linksError !== null && !kp.linksLoading;

  // Файлы, брошенные в окно: сразу в общую очередь загрузки (раздел — у каждого файла свой).
  const { add: addToQueue, reset: resetQueue, start: startQueue, running: dropRunning } = dropQueue;
  const handleDropped = useCallback(
    (dropped: File[], folder: string) => {
      if (!tenderNumber) return;
      if (!dropRunning) resetQueue();
      addToQueue(dropped, folder);
      void startQueue(tenderNumber, '').then((ok) => {
        if (ok > 0) void kp.reload();
      });
    },
    [tenderNumber, dropRunning, addToQueue, resetQueue, startQueue, kp],
  );
  const dropZone = useKpDropZone(canUpload, handleDropped);

  const files = useMemo(() => kp.data?.files ?? [], [kp.data]);
  const visible = useMemo(() => filterKpFiles(files, query), [files, query]);
  const folders = useMemo(() => Array.from(new Set(files.map((f) => f.folder))).sort(), [files]);
  const totalBytes = useMemo(() => visible.reduce((sum, f) => sum + f.size_bytes, 0), [visible]);

  if (!tenderNumber) {
    return <Alert type="warning" showIcon message="В карточке не указан номер тендера" />;
  }
  if (kp.loading && !kp.data) return <Skeleton active paragraph={{ rows: 4 }} />;
  if (kp.error && !kp.data) {
    return (
      <Alert
        type="error"
        showIcon
        message="Не удалось загрузить КП"
        description={kp.error}
        action={
          <Button size="small" onClick={() => void kp.reload()}>
            Повторить
          </Button>
        }
      />
    );
  }

  return (
    <div className={styles.tab} style={cssVars} {...dropZone.handlers}>
      {dropZone.dragging ? (
        <div className={styles.dropOverlay} aria-hidden>
          <div className={styles.dropLabel}>
            Отпустите, чтобы загрузить в КП
            <span className={styles.dropHint}>
              {dropZone.hoverFolder ? `в раздел ${folderLabel(dropZone.hoverFolder)}` : 'в корень'}
            </span>
          </div>
        </div>
      ) : null}
      <div className={styles.toolbar}>
        <Input
          className={styles.search}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          allowClear
          placeholder="Поиск по имени файла и разделу"
          aria-label="Поиск по КП"
        />
        {canUpload ? (
          <Button type="primary" className={styles.btn} icon={<UploadOutlined />} onClick={() => setUploadOpen(true)}>
            Загрузить КП
          </Button>
        ) : null}
      </div>
      <div className={linkStyles.counterRow}>
        <div className={styles.counter}>
          {visible.length} {pluralFiles(visible.length)} · {formatTotalSize(totalBytes)}
          {query.trim() && visible.length !== files.length ? ` (всего ${files.length})` : ''}
        </div>
        {files.length > 0 ? (
          <Button
            className={styles.btn}
            icon={<CopyOutlined />}
            disabled={!visible.some((f) => kp.links.has(f.id))}
            onClick={() => copyBlock(kpAllSectionsText(visible, kp.links))}
          >
            Скопировать все ссылки
          </Button>
        ) : null}
      </div>
      {files.length > 0 ? (
        <div className={linkStyles.hint}>Ссылки бессрочные: файл откроет любой, у кого есть ссылка</div>
      ) : null}
      {linksFailed ? (
        <Alert
          type="warning"
          showIcon
          message="Не удалось получить ссылки"
          description={kp.linksError}
          className={styles.alert}
          action={
            <Button className={styles.btn} onClick={() => void kp.reloadLinks()}>
              Повторить
            </Button>
          }
        />
      ) : null}
      {kp.error ? <Alert type="error" showIcon message={kp.error} className={styles.alert} /> : null}
      {files.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="КП пока нет" />
      ) : visible.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Ничего не найдено" />
      ) : (
        <KpGroups files={visible} allFiles={files} links={kp.links} linksFailed={linksFailed}
          busyId={actions.busyId} onOpen={(f) => void actions.open(f)}
          onDownload={(f) => void actions.download(f)}
          onShare={setShareFile}
          dropFolder={dropZone.dragging ? dropZone.hoverFolder : null}
          onDelete={(f) => void actions.remove(f)} />
      )}
      {dropQueue.items.length > 0 ? (
        <div className={styles.queueBox}>
          <div className={styles.queueBoxHead}>
            <span>Загрузка файлов</span>
            {!dropQueue.running ? (
              <Button type="text" size="small" onClick={dropQueue.reset}>
                Скрыть
              </Button>
            ) : null}
          </div>
          <KpUploadQueueList
            items={dropQueue.items}
            running={dropQueue.running}
            onRemove={dropQueue.remove}
            links={kp.links}
            linksFailed={linksFailed}
          />
        </div>
      ) : null}
      <KpPreviewModal tenderNumber={tenderNumber} file={actions.preview} onClose={actions.closePreview} />
      <KpShareModal
        tenderNumber={tenderNumber}
        file={shareFile}
        onClose={() => setShareFile(null)}
        onChanged={(revoked) => kp.reloadLinks(revoked ? shareFile?.id : undefined)}
      />
      {kp.data?.can_upload ? (
        <KpUploadModal
          open={uploadOpen}
          tenderNumber={tenderNumber}
          folders={folders}
          links={kp.links}
          linksFailed={linksFailed}
          onClose={() => setUploadOpen(false)}
          onUploaded={() => void kp.reload()}
        />
      ) : null}
    </div>
  );
};
