import { FC, useCallback, useEffect, useMemo, useState } from 'react';
import { Alert, App, Button, Checkbox, Drawer, Empty, Skeleton, Space } from 'antd';
import { DownloadOutlined } from '@ant-design/icons';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import {
  createQaPackage,
  fetchQaPackageCandidates,
  fetchQaPackageFileBlob,
  getQaPackageErrorMessage,
  getQaPackageFileName,
} from '../../../../lib/api/tenderQaPackages';
import { useQaCssVars } from './hooks/useQaCssVars';
import { PackagePreviewTable, PackageWizardList, type IWizardEntry } from './PackageWizardParts';
import { saveBlobAsFile } from './qaDownload';
import type { IQaSectionContext } from './qaSectionTypes';
import styles from './qaPackages.module.css';

export const NO_CANDIDATES_TEXT = 'Нет вопросов, готовых к отправке';

interface IPackageWizardProps {
  open: boolean;
  ctx: IQaSectionContext;
  onClose: () => void;
  /** Пакет сформирован (файл скачан или нет) — обновить списки раздела. */
  onCreated: () => void;
}

/** «Скачать форму для заказчика»: кандидаты, порядок, галочки, предпросмотр, «Сформировать и скачать». */
export const PackageWizard: FC<IPackageWizardProps> = ({ open, ctx, onClose, onCreated }) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  const { tenderNumber } = ctx;

  const [entries, setEntries] = useState<IWizardEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [includeNotes, setIncludeNotes] = useState(false);
  const [includeAttachments, setIncludeAttachments] = useState(false);
  const [busy, setBusy] = useState(false);

  const loadCandidates = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list: IQaQuestionItem[] = await fetchQaPackageCandidates(tenderNumber);
      setEntries(list.map((question) => ({ question, checked: true })));
    } catch (err) {
      setError(getQaPackageErrorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [tenderNumber]);

  useEffect(() => {
    if (!open) return;
    setEntries([]);
    setIncludeNotes(false);
    setIncludeAttachments(false);
    void loadCandidates();
  }, [open, loadCandidates]);

  const selected = useMemo(() => entries.filter((e) => e.checked).map((e) => e.question), [entries]);

  const toggle = (index: number) =>
    setEntries((prev) => prev.map((e, i) => (i === index ? { ...e, checked: !e.checked } : e)));

  const move = (index: number, delta: -1 | 1) =>
    setEntries((prev) => {
      const target = index + delta;
      if (target < 0 || target >= prev.length) return prev;
      const next = [...prev];
      [next[index], next[target]] = [next[target], next[index]];
      return next;
    });

  const handleCreate = async () => {
    if (selected.length === 0) {
      message.warning('Отметьте хотя бы один вопрос');
      return;
    }
    setBusy(true);
    try {
      const pkg = await createQaPackage(tenderNumber, {
        question_ids: selected.map((q) => q.id),
        include_notes: includeNotes,
        include_attachments: includeAttachments,
      });
      // Пакет уже создан: повторять create нельзя (вопросы уже в пакете) — файл всегда можно скачать из «Пакетов».
      try {
        const blob = await fetchQaPackageFileBlob(tenderNumber, pkg.id);
        saveBlobAsFile(blob, getQaPackageFileName(tenderNumber, pkg));
        message.success(`Пакет №${pkg.number} сформирован. После отправки заказчику отметьте его отправленным`);
      } catch (downloadErr) {
        message.warning(
          `Пакет №${pkg.number} сформирован, но файл не скачался (${getQaPackageErrorMessage(downloadErr)}). Скачайте его в сегменте «Пакеты»`,
        );
      }
      onCreated();
      onClose();
    } catch (err) {
      message.error(getQaPackageErrorMessage(err));
      // Конфликт: часть вопросов уже в другом пакете — список кандидатов устарел.
      if (getQaErrorInfo(err).status === 409) void loadCandidates();
    } finally {
      setBusy(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      width={isMobile ? '100%' : 960}
      title="Форма для заказчика"
      destroyOnHidden
      footer={
        <Space wrap>
          <Button
            type="primary"
            className={styles.touchBtn}
            icon={<DownloadOutlined />}
            loading={busy}
            disabled={selected.length === 0}
            onClick={() => void handleCreate()}
          >
            Сформировать и скачать{selected.length ? ` (${selected.length})` : ''}
          </Button>
          <Button className={styles.touchBtn} onClick={onClose}>
            Закрыть
          </Button>
        </Space>
      }
    >
      <div className={`${styles.scope} ${styles.stack}`} style={cssVars}>
        {loading ? <Skeleton active paragraph={{ rows: 6 }} /> : null}
        {error ? <Alert type="error" showIcon message="Не удалось загрузить вопросы" description={error} /> : null}
        {!loading && !error && entries.length === 0 ? <Empty description={NO_CANDIDATES_TEXT} /> : null}

        {entries.length > 0 ? (
          <>
            <PackageWizardList entries={entries} onToggle={toggle} onMove={move} />
            <div className={styles.stack}>
              <Checkbox checked={includeNotes} onChange={(e) => setIncludeNotes(e.target.checked)}>
                Добавить пояснения для заказчика
              </Checkbox>
              <Checkbox checked={includeAttachments} onChange={(e) => setIncludeAttachments(e.target.checked)}>
                Добавить картинки (только помеченные для заказчика)
              </Checkbox>
            </div>
            <h4 className={styles.heading}>Предпросмотр формы</h4>
            <PackagePreviewTable selected={selected} includeNotes={includeNotes} />
          </>
        ) : null}
      </div>
    </Drawer>
  );
};
