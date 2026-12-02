import { FC, useMemo, useState } from 'react';
import { Alert, Button, Empty, Input, Skeleton } from 'antd';
import { UploadOutlined } from '@ant-design/icons';
import { useQaCssVars } from '../qa/hooks/useQaCssVars';
import { useTenderKpFiles } from './hooks/useTenderKpFiles';
import { useKpFileActions } from './hooks/useKpFileActions';
import { KpGroups } from './KpGroups';
import { KpUploadModal } from './KpUploadModal';
import { filterKpFiles, formatTotalSize, pluralFiles } from './kpFormat';
import styles from './kp.module.css';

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
  const actions = useKpFileActions(tenderNumber ?? '', kp.reload);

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
    <div className={styles.tab} style={cssVars}>
      <div className={styles.toolbar}>
        <Input
          className={styles.search}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          allowClear
          placeholder="Поиск по имени файла и разделу"
          aria-label="Поиск по КП"
        />
        {kp.data?.can_upload ? (
          <Button type="primary" className={styles.btn} icon={<UploadOutlined />} onClick={() => setUploadOpen(true)}>
            Загрузить КП
          </Button>
        ) : null}
      </div>
      <div className={styles.counter}>
        {visible.length} {pluralFiles(visible.length)} · {formatTotalSize(totalBytes)}
        {query.trim() && visible.length !== files.length ? ` (всего ${files.length})` : ''}
      </div>
      {kp.error ? <Alert type="error" showIcon message={kp.error} className={styles.alert} /> : null}
      {files.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="КП пока нет" />
      ) : visible.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Ничего не найдено" />
      ) : (
        <KpGroups files={visible} busyId={actions.busyId} onOpen={(f) => void actions.open(f)} onDelete={(f) => void actions.remove(f)} />
      )}
      {kp.data?.can_upload ? (
        <KpUploadModal
          open={uploadOpen}
          tenderNumber={tenderNumber}
          folders={folders}
          onClose={() => setUploadOpen(false)}
          onUploaded={() => void kp.reload()}
        />
      ) : null}
    </div>
  );
};
