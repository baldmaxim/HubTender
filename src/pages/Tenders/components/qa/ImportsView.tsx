import { FC } from 'react';
import { Button, Empty, Table, Tag } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaSource } from '../../../../lib/api/tenderQaPackages.types';
import { useTenderQaImports } from './hooks/useTenderQaImports';
import { formatDateTime } from './qaFormat';
import type { IQaSectionContext } from './qaSectionTypes';
import { SOURCE_KIND_LABEL } from './statusMeta';
import styles from './qaPackages.module.css';

interface IImportsViewProps {
  ctx: IQaSectionContext;
  refreshKey: number;
  /** Открыть источник в ImportDrawer на шаге 3. */
  onOpen: (sourceId: string) => void;
}

const sourceTitle = (s: IQaSource): string =>
  s.kind === 'xlsx'
    ? (s.file_name ?? 'Файл Excel')
    : [s.email_from, s.email_subject].filter(Boolean).join(' — ') || 'Письмо';

const sourceDate = (s: IQaSource): string => formatDateTime(s.kind === 'email' ? (s.email_date ?? s.created_at) : s.created_at);

const SourceStatus: FC<{ source: IQaSource }> = ({ source }) =>
  source.status === 'confirmed' ? <Tag color="green">Подтверждён</Tag> : <Tag color="gold">В работе</Tag>;

/** Сегмент «Загрузки» (координатор): история источников ответов. */
export const ImportsView: FC<IImportsViewProps> = ({ ctx, refreshKey, onOpen }) => {
  const { isMobile } = useIsMobile();
  const imports = useTenderQaImports(ctx.tenderNumber, refreshKey);
  const items = imports.data ?? [];

  const columns: ColumnsType<IQaSource> = [
    { title: 'Вид', width: 120, render: (_: unknown, s) => SOURCE_KIND_LABEL[s.kind] ?? s.kind },
    {
      title: 'Файл / отправитель',
      render: (_: unknown, s) => <span className={styles.clamp3}>{sourceTitle(s)}</span>,
    },
    { title: 'Дата', width: 150, render: (_: unknown, s) => sourceDate(s) },
    { title: 'Статус', width: 120, render: (_: unknown, s) => <SourceStatus source={s} /> },
    { title: 'Строк', dataIndex: 'rows_total', width: 80, align: 'center' },
    { title: 'Ожидает', dataIndex: 'rows_pending', width: 90, align: 'center' },
    { title: 'Подтверждено', dataIndex: 'rows_confirmed', width: 120, align: 'center' },
    {
      title: '',
      width: 110,
      render: (_: unknown, s) => <Button onClick={() => onOpen(s.id)}>Открыть</Button>,
    },
  ];

  return (
    <div className={styles.stack}>
      {imports.error ? <div className={styles.error}>Не удалось загрузить историю: {imports.error.message}</div> : null}
      {isMobile ? (
        items.length === 0 && !imports.loading ? (
          <Empty description="Загрузок пока нет" />
        ) : (
          items.map((s) => (
            <div key={s.id} className={styles.card}>
              <span className={styles.cardHead}>
                <strong>{SOURCE_KIND_LABEL[s.kind] ?? s.kind}</strong>
                <SourceStatus source={s} />
              </span>
              <span className={styles.clamp3}>{sourceTitle(s)}</span>
              <span className={styles.muted}>{sourceDate(s)}</span>
              <span>
                Строк: {s.rows_total} · ожидает: {s.rows_pending} · подтверждено: {s.rows_confirmed}
              </span>
              <Button onClick={() => onOpen(s.id)}>Открыть</Button>
            </div>
          ))
        )
      ) : (
        <div className={styles.tableWrap}>
          <Table<IQaSource>
            size="small"
            rowKey="id"
            columns={columns}
            dataSource={items}
            loading={imports.loading}
            scroll={{ x: 900 }}
            pagination={{ pageSize: 20, hideOnSinglePage: true, showSizeChanger: false }}
            locale={{ emptyText: 'Загрузок пока нет' }}
          />
        </div>
      )}
    </div>
  );
};
