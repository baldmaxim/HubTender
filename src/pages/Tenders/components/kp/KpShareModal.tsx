import { FC, useRef, useState } from 'react';
import { App, Button, Input, Modal, Popconfirm, Segmented, Spin, Tag } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import type { InputRef } from 'antd';
import type { IKpShareLink, ITenderKpFile, KpShareStatus, KpShareTtlDays } from '../../../../lib/api/tenderKp';
import { useQaCssVars } from '../qa/hooks/useQaCssVars';
import { copyText, formatDateTime } from '../qa/qaFormat';
import { useKpCopy } from './hooks/useKpCopy';
import { useKpShareLinks } from './hooks/useKpShareLinks';
import styles from './kp.module.css';
import linkStyles from './kpLinks.module.css';

interface IKpShareModalProps {
  tenderNumber: string;
  /** Файл, которым делимся; null — окно закрыто. */
  file: ITenderKpFile | null;
  onClose: () => void;
  /** После создания или отзыва ссылки: перечитать постоянные ссылки вкладки. */
  onChanged: (revokedPermanent: boolean) => Promise<void>;
}

const TTL_OPTIONS: { label: string; value: KpShareTtlDays }[] = [
  { label: 'Бессрочно', value: 0 },
  { label: '30 дней', value: 30 },
  { label: '7 дней', value: 7 },
  { label: '1 день', value: 1 },
];

const STATUS_TAG: Record<KpShareStatus, { label: string; color: string }> = {
  active: { label: 'Действует', color: 'success' },
  expired: { label: 'Истекла', color: 'default' },
  revoked: { label: 'Отозвана', color: 'error' },
};

const renderLink = (link: IKpShareLink, onRevoke: (id: string) => void, onCopy: (url: string) => void) => {
  const { url } = link; // есть только у живой постоянной ссылки
  const tag = STATUS_TAG[link.status];
  return (
    <div key={link.id} className={styles.shareItem}>
      <div className={styles.shareItemMain}>
        <Tag color={tag.color} className={styles.shareTag}>
          {tag.label}
        </Tag>
        <div className={styles.meta}>
          <span>
            Создана {formatDateTime(link.created_at)}
            {link.created_by_name ? `, ${link.created_by_name}` : ''}
          </span>
          <span>{link.expires_at ? `До ${formatDateTime(link.expires_at)}` : 'Бессрочно'}</span>
          <span>Открытий: {link.open_count}</span>
          {link.last_opened_at ? <span>Последнее: {formatDateTime(link.last_opened_at)}</span> : null}
        </div>
      </div>
      <div className={linkStyles.itemActions}>
        {url ? (
          <Button className={styles.btn} icon={<CopyOutlined />} onClick={() => onCopy(url)}>
            Копировать
          </Button>
        ) : null}
        {link.can_revoke && link.status === 'active' ? (
          <Popconfirm
            title="Отозвать ссылку?"
            description={
              url ? 'По ней файл больше не откроется. Вместо неё появится новая' : 'По ней файл больше не откроется'
            }
            okText="Отозвать"
            cancelText="Отмена"
            okButtonProps={{ danger: true }}
            onConfirm={() => onRevoke(link.id)}
          >
            <Button danger className={styles.btn}>
              Отозвать
            </Button>
          </Popconfirm>
        ) : null}
      </div>
    </div>
  );
};

/** Внешняя ссылка на файл КП: создание, копирование, список и отзыв. */
export const KpShareModal: FC<IKpShareModalProps> = ({ tenderNumber, file, onClose, onChanged }) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const share = useKpShareLinks(tenderNumber, file?.id ?? null, onChanged);
  const { copyUrl } = useKpCopy();
  const [ttl, setTtl] = useState<KpShareTtlDays>(0);
  const inputRef = useRef<InputRef>(null);

  const handleCopy = async () => {
    if (!share.created) return;
    if (await copyText(share.created.url)) {
      message.success('Ссылка скопирована');
    } else {
      inputRef.current?.select();
      message.warning('Не удалось скопировать — выделите и скопируйте вручную');
    }
  };

  return (
    <Modal
      open={file !== null}
      onCancel={onClose}
      title={`Внешняя ссылка — ${file?.file_name ?? ''}`}
      className={styles.shareModal}
      rootClassName={styles.modalRoot}
      width="min(640px, calc(100vw - 16px))"
      footer={null}
      destroyOnHidden
    >
      <div style={cssVars} className={styles.shareBody}>
        <div className={styles.shareCreate}>
          <Segmented<KpShareTtlDays>
            block
            className={linkStyles.ttl}
            options={TTL_OPTIONS}
            value={ttl}
            onChange={setTtl}
            disabled={share.creating}
          />
          <Button
            type="primary"
            className={styles.btn}
            loading={share.creating}
            onClick={() => void share.create(ttl)}
          >
            Создать ссылку
          </Button>
        </div>
        <div className={styles.shareWarn}>Файл откроет любой, у кого есть ссылка</div>
        {share.created ? (
          <div className={styles.shareCreated}>
            <div className={styles.shareUrlRow}>
              <Input
                ref={inputRef}
                className={styles.shareUrl}
                value={share.created.url}
                readOnly
                onFocus={(e) => e.target.select()}
                aria-label="Внешняя ссылка"
              />
              <Button className={styles.btn} icon={<CopyOutlined />} onClick={() => void handleCopy()}>
                Копировать
              </Button>
            </div>
            <div className={styles.meta}>
              {share.created.expires_at
                ? `Действует до ${formatDateTime(share.created.expires_at)}. Ссылку видно только сейчас — скопируйте её.`
                : 'Бессрочно'}
            </div>
          </div>
        ) : null}
        <div className={styles.shareListTitle}>Ссылки файла</div>
        {share.loading && share.items.length === 0 ? (
          <div className={styles.previewCenter}>
            <Spin />
          </div>
        ) : share.items.length === 0 ? (
          <div className={styles.shareEmpty}>Ссылок ещё нет</div>
        ) : (
          <div className={styles.shareList}>{share.items.map((l) => renderLink(l, (id) => void share.revoke(id), copyUrl))}</div>
        )}
      </div>
    </Modal>
  );
};
