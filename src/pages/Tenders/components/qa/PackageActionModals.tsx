import { FC, useEffect, useState } from 'react';
import { App, DatePicker, Input, Modal } from 'antd';
import dayjs, { type Dayjs } from 'dayjs';
import {
  cancelQaPackage,
  getQaPackageErrorMessage,
  sendQaPackage,
} from '../../../../lib/api/tenderQaPackages';
import type { IQaPackage } from '../../../../lib/api/tenderQaPackages.types';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { useQaCssVars } from './hooks/useQaCssVars';
import styles from './qaPackages.module.css';

interface IPackageModalProps {
  tenderNumber: string;
  /** null — модалка закрыта. */
  pkg: IQaPackage | null;
  onClose: () => void;
  /** Операция выполнена или данные устарели (конфликт) — список надо перечитать. */
  onDone: () => void;
}

/** «Отметить отправленным»: дата письма (по умолчанию сегодня) и ссылка на письмо. */
export const PackageSendModal: FC<IPackageModalProps> = ({ tenderNumber, pkg, onClose, onDone }) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const [date, setDate] = useState<Dayjs>(dayjs());
  const [ref, setRef] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (pkg) {
      setDate(dayjs());
      setRef('');
    }
  }, [pkg]);

  const submit = async () => {
    if (!pkg) return;
    setBusy(true);
    try {
      await sendQaPackage(tenderNumber, pkg.id, pkg.row_version, {
        // Дата без зоны (YYYY-MM-DD): сервер трактует её как МСК, toISOString() сдвинул бы день.
        sent_date: date.format('YYYY-MM-DD'),
        outgoing_ref: ref.trim() || undefined,
      });
      message.success(`Пакет №${pkg.number} отмечен отправленным`);
      onDone();
      onClose();
    } catch (err) {
      message.error(getQaPackageErrorMessage(err));
      if (getQaErrorInfo(err).status === 409) {
        // Пакет изменился или состояние устарело — перечитать список и закрыть форму с устаревшей версией.
        onDone();
        onClose();
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={pkg !== null}
      title={pkg ? `Пакет №${pkg.number}: отметить отправленным` : ''}
      okText="Отметить"
      okButtonProps={{ className: styles.touchBtn }}
      cancelButtonProps={{ className: styles.touchBtn }}
      cancelText="Отмена"
      confirmLoading={busy}
      onOk={() => void submit()}
      onCancel={onClose}
      destroyOnHidden
    >
      <div className={`${styles.scope} ${styles.stack}`} style={cssVars}>
        <label className={styles.stack}>
          <span>Дата письма</span>
          <DatePicker
            className={styles.fullWidth}
            value={date}
            format="DD.MM.YYYY"
            allowClear={false}
            onChange={(v) => v && setDate(v)}
          />
        </label>
        <label className={styles.stack}>
          <span>Ссылка на письмо</span>
          <Input
            value={ref}
            allowClear
            maxLength={500}
            placeholder="Ссылка или номер исходящего письма"
            onChange={(e) => setRef(e.target.value)}
          />
        </label>
      </div>
    </Modal>
  );
};

/** «Отменить»: причина обязательна; только для пакета в статусе «Сформирован». */
export const PackageCancelModal: FC<IPackageModalProps> = ({ tenderNumber, pkg, onClose, onDone }) => {
  const { message } = App.useApp();
  const cssVars = useQaCssVars();
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (pkg) setReason('');
  }, [pkg]);

  const submit = async () => {
    if (!pkg) return;
    if (!reason.trim()) {
      message.warning('Укажите причину отмены');
      return;
    }
    setBusy(true);
    try {
      await cancelQaPackage(tenderNumber, pkg.id, pkg.row_version, reason.trim());
      message.success(`Пакет №${pkg.number} отменён`);
      onDone();
      onClose();
    } catch (err) {
      message.error(getQaPackageErrorMessage(err));
      if (getQaErrorInfo(err).status === 409) {
        // Пакет изменился или состояние устарело — перечитать список и закрыть форму с устаревшей версией.
        onDone();
        onClose();
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={pkg !== null}
      title={pkg ? `Пакет №${pkg.number}: отменить` : ''}
      okText="Отменить пакет"
      okButtonProps={{ danger: true, disabled: !reason.trim(), className: styles.touchBtn }}
      cancelButtonProps={{ className: styles.touchBtn }}
      cancelText="Назад"
      confirmLoading={busy}
      onOk={() => void submit()}
      onCancel={onClose}
      destroyOnHidden
    >
      <div className={`${styles.scope} ${styles.stack}`} style={cssVars}>
        <Input.TextArea
          value={reason}
          allowClear
          autoSize={{ minRows: 3, maxRows: 8 }}
          maxLength={2000}
          placeholder="Причина отмены (обязательно)"
          onChange={(e) => setReason(e.target.value)}
        />
      </div>
    </Modal>
  );
};
