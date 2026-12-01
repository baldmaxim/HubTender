import { FC, ReactElement, useState } from 'react';
import { App, Button, Empty, Space, Table, Tag, Tooltip } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { CloseCircleOutlined, DownloadOutlined, PlusOutlined, SendOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import {
  fetchQaPackageFileBlob,
  getQaPackageErrorMessage,
  getQaPackageFileName,
} from '../../../../lib/api/tenderQaPackages';
import type { IQaPackage } from '../../../../lib/api/tenderQaPackages.types';
import { useTenderQaPackages } from './hooks/useTenderQaPackages';
import { PackageCancelModal, PackageSendModal } from './PackageActionModals';
import { PackageItemsLoader } from './PackageItemsList';
import { PackageWizard } from './PackageWizard';
import { saveBlobAsFile } from './qaDownload';
import { formatDate, formatDateTime, safeHref } from './qaFormat';
import type { IQaSectionContext } from './qaSectionTypes';
import { PACKAGE_STATUS_META } from './statusMeta';
import styles from './qaPackages.module.css';

interface IPackagesViewProps {
  ctx: IQaSectionContext;
  /** Счётчик обновления: растёт при формировании пакета в мастере и подтверждении импорта. */
  refreshKey: number;
  /** Пакет изменился — перечитать списки раздела. */
  onChanged: () => void;
}

const OutgoingRef: FC<{ value: string | null }> = ({ value }) => {
  if (!value) return <span className={styles.muted}>—</span>;
  const href = safeHref(value);
  return href ? (
    <a href={href} target="_blank" rel="noopener noreferrer">
      Письмо
    </a>
  ) : (
    <span>{value}</span>
  );
};

const StatusTag: FC<{ pkg: IQaPackage }> = ({ pkg }) => {
  const meta = PACKAGE_STATUS_META[pkg.status] ?? { label: pkg.status, color: 'default' };
  return <Tag color={meta.color}>{meta.label}</Tag>;
};

/** Сегмент «Пакеты» (координатор): список пакетов, скачивание, «отправлен», отмена. */
export const PackagesView: FC<IPackagesViewProps> = ({ ctx, refreshKey, onChanged }) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const { tenderNumber } = ctx;
  const packages = useTenderQaPackages(tenderNumber, refreshKey);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [sendTarget, setSendTarget] = useState<IQaPackage | null>(null);
  const [cancelTarget, setCancelTarget] = useState<IQaPackage | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [openCards, setOpenCards] = useState<Set<string>>(new Set());

  const items = packages.data ?? [];

  const handleDownload = async (pkg: IQaPackage) => {
    setDownloadingId(pkg.id);
    try {
      const blob = await fetchQaPackageFileBlob(tenderNumber, pkg.id);
      saveBlobAsFile(blob, getQaPackageFileName(tenderNumber, pkg));
    } catch (err) {
      message.error(getQaPackageErrorMessage(err));
    } finally {
      setDownloadingId(null);
    }
  };

  const handleDone = () => {
    void packages.reload();
    void ctx.reloadQuestions();
    onChanged();
  };

  /** compact: иконки с подсказкой (таблица на десктопе); иначе кнопки с подписями (карточка на телефоне). */
  const renderActions = (pkg: IQaPackage, compact: boolean) => {
    const wrap = (label: string, button: ReactElement) =>
      compact ? <Tooltip title={label}>{button}</Tooltip> : button;
    return (
      <Space wrap size={compact ? 4 : 8}>
        {wrap(
          'Скачать',
          <Button
            icon={<DownloadOutlined />}
            aria-label="Скачать"
            className={styles.touchBtn}
            disabled={!pkg.has_file}
            loading={downloadingId === pkg.id}
            onClick={() => void handleDownload(pkg)}
          >
            {compact ? null : 'Скачать'}
          </Button>,
        )}
        {pkg.status === 'formed' ? (
          <>
            {wrap(
              'Отметить отправленным',
              <Button className={styles.touchBtn} icon={<SendOutlined />} aria-label="Отметить отправленным" onClick={() => setSendTarget(pkg)}>
                {compact ? null : 'Отметить отправленным'}
              </Button>,
            )}
            {wrap(
              'Отменить',
              <Button className={styles.touchBtn} danger icon={<CloseCircleOutlined />} aria-label="Отменить" onClick={() => setCancelTarget(pkg)}>
                {compact ? null : 'Отменить'}
              </Button>,
            )}
          </>
        ) : null}
      </Space>
    );
  };

  const columns: ColumnsType<IQaPackage> = [
    { title: '№', dataIndex: 'number', width: 70, render: (n: number) => `№ ${n}` },
    {
      title: 'Сформирован',
      width: 160,
      render: (_: unknown, pkg) => (
        <span>
          {formatDateTime(pkg.formed_at)}
          {pkg.formed_by_name ? <span className={styles.muted}> · {pkg.formed_by_name}</span> : null}
        </span>
      ),
    },
    { title: 'Статус', width: 110, render: (_: unknown, pkg) => <StatusTag pkg={pkg} /> },
    { title: 'Вопросов', dataIndex: 'items_count', width: 100, align: 'center' },
    {
      title: 'Отправлен',
      width: 110,
      render: (_: unknown, pkg) => (pkg.sent_date ? formatDate(pkg.sent_date) : <span className={styles.muted}>—</span>),
    },
    { title: 'Исходящее письмо', width: 120, render: (_: unknown, pkg) => <OutgoingRef value={pkg.outgoing_ref} /> },
    {
      title: 'Действия',
      width: 130,
      fixed: 'right',
      render: (_: unknown, pkg) => renderActions(pkg, true),
    },
  ];

  const toggleCard = (id: string) =>
    setOpenCards((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <div className={styles.stack}>
      <div>
        <Button type="primary" icon={<PlusOutlined />} className={styles.touchBtn} onClick={() => setWizardOpen(true)}>
          Сформировать пакет
        </Button>
      </div>
      {packages.error ? (
        <div className={styles.error}>Не удалось загрузить пакеты: {packages.error.message}</div>
      ) : null}

      {isMobile ? (
        items.length === 0 && !packages.loading ? (
          <Empty description="Пакетов пока нет" />
        ) : (
          items.map((pkg) => (
            <div key={pkg.id} className={styles.card}>
              <span className={styles.cardHead}>
                <strong>Пакет № {pkg.number}</strong>
                <StatusTag pkg={pkg} />
              </span>
              <span className={styles.muted}>Сформирован: {formatDateTime(pkg.formed_at)}</span>
              <span>Вопросов: {pkg.items_count}</span>
              {pkg.sent_date ? <span>Отправлен: {formatDate(pkg.sent_date)}</span> : null}
              {pkg.outgoing_ref ? (
                <span>
                  Исходящее письмо: <OutgoingRef value={pkg.outgoing_ref} />
                </span>
              ) : null}
              {pkg.cancel_reason ? <span className={styles.muted}>Причина отмены: {pkg.cancel_reason}</span> : null}
              {renderActions(pkg, false)}
              <Button type="link" onClick={() => toggleCard(pkg.id)}>
                {openCards.has(pkg.id) ? 'Скрыть состав' : 'Показать состав'}
              </Button>
              {openCards.has(pkg.id) ? <PackageItemsLoader tenderNumber={tenderNumber} pkg={pkg} /> : null}
            </div>
          ))
        )
      ) : (
        <div className={styles.tableWrap}>
          <Table<IQaPackage>
            size="small"
            rowKey="id"
            columns={columns}
            dataSource={items}
            loading={packages.loading}
            scroll={{ x: 800 }}
            pagination={{ pageSize: 20, hideOnSinglePage: true, showSizeChanger: false }}
            locale={{ emptyText: 'Пакетов пока нет' }}
            expandable={{
              expandedRowRender: (pkg) => (
                <div className={styles.stack}>
                  {pkg.cancel_reason ? <span className={styles.muted}>Причина отмены: {pkg.cancel_reason}</span> : null}
                  <PackageItemsLoader tenderNumber={tenderNumber} pkg={pkg} />
                </div>
              ),
            }}
          />
        </div>
      )}

      <PackageWizard
        open={wizardOpen}
        ctx={ctx}
        onClose={() => setWizardOpen(false)}
        onCreated={handleDone}
      />
      <PackageSendModal tenderNumber={tenderNumber} pkg={sendTarget} onClose={() => setSendTarget(null)} onDone={handleDone} />
      <PackageCancelModal
        tenderNumber={tenderNumber}
        pkg={cancelTarget}
        onClose={() => setCancelTarget(null)}
        onDone={handleDone}
      />
    </div>
  );
};
