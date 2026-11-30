import { FC, useState } from 'react';
import { Alert, App, Button, Modal, Steps, Upload } from 'antd';
import type { UploadFile } from 'antd/es/upload/interface';
import { UploadOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { applyQaLegacy, previewQaLegacy } from '../../../../lib/api/tenderQaLegacy';
import type {
  IQaLegacyApplyResult,
  IQaLegacyPreview,
  QaLegacyDirection,
} from '../../../../lib/api/tenderQaLegacy.types';
import { useQaCssVars } from './hooks/useQaCssVars';
import { LegacyPreviewStep } from './LegacyPreviewStep';
import { LegacyResultStep } from './LegacyResultStep';
import type { LegacyDirectionChoice } from './legacyMeta';
import { MAX_ATTACHMENT_BYTES } from './qaFormat';
import type { IQaSectionContext } from './qaSectionTypes';
import legacy from './qaLegacy.module.css';
import styles from './qaPackages.module.css';

interface ILegacyImportModalProps {
  open: boolean;
  ctx: IQaSectionContext;
  onClose: () => void;
}

/** «Перенос из таблицы»: файл → предварительный прогон (без записи) → запись → итог. */
export const LegacyImportModal: FC<ILegacyImportModalProps> = ({ open, ctx, onClose }) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  const { tenderNumber } = ctx;

  const [step, setStep] = useState(0);
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<IQaLegacyPreview | null>(null);
  const [directions, setDirections] = useState<Record<string, LegacyDirectionChoice>>({});
  const [applyChanges, setApplyChanges] = useState(false);
  const [result, setResult] = useState<IQaLegacyApplyResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const fileList: UploadFile[] = file ? [{ uid: file.name, name: file.name, status: 'done' }] : [];

  const pickFile = (picked: File): false => {
    if (!/\.xlsx$/i.test(picked.name)) {
      message.error('Нужен файл Excel (.xlsx)');
    } else if (picked.size > MAX_ATTACHMENT_BYTES) {
      message.error('Файл больше 15 МБ');
    } else {
      setFile(picked);
      setError(null);
    }
    return false;
  };

  const runPreview = async () => {
    if (!file) return;
    setBusy(true);
    setError(null);
    try {
      const data = await previewQaLegacy(tenderNumber, file);
      setPreview(data);
      setDirections({});
      setApplyChanges(false);
      setStep(1);
    } catch (err) {
      setError(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  const runApply = async () => {
    if (!file || !preview) return;
    const sheetDirection: Record<string, QaLegacyDirection> = {};
    preview.sheets.forEach((s) => {
      const choice = directions[s.sheet];
      if (s.direction_required && choice && choice !== 'skip') sheetDirection[s.sheet] = choice;
    });
    setBusy(true);
    setError(null);
    try {
      const data = await applyQaLegacy(tenderNumber, file, {
        expected_sha256: preview.file_sha256,
        apply_changes: applyChanges,
        sheet_direction: sheetDirection,
      });
      setResult(data);
      setStep(2);
      await Promise.all([ctx.reloadQuestions(), ctx.reloadClarifications()]);
    } catch (err) {
      setError(getQaErrorInfo(err).message);
    } finally {
      setBusy(false);
    }
  };

  const backToFile = () => {
    setStep(0);
    setPreview(null);
    setError(null);
  };

  const footer =
    step === 0 ? (
      <>
        <Button className={styles.touchBtn} onClick={onClose}>
          Отмена
        </Button>
        <Button
          type="primary"
          className={styles.touchBtn}
          disabled={!file}
          loading={busy}
          onClick={() => void runPreview()}
        >
          Предварительный прогон
        </Button>
      </>
    ) : step === 1 ? (
      <>
        <Button className={styles.touchBtn} disabled={busy} onClick={backToFile}>
          Другой файл
        </Button>
        <Button type="primary" className={styles.touchBtn} loading={busy} onClick={() => void runApply()}>
          Записать в TenderHUB
        </Button>
      </>
    ) : (
      <Button type="primary" className={styles.touchBtn} onClick={onClose}>
        Закрыть
      </Button>
    );

  return (
    <Modal
      open={open}
      onCancel={onClose}
      title="Перенос из таблицы"
      width={isMobile ? '100vw' : 960}
      wrapClassName={legacy.wrap}
      maskClosable={false}
      destroyOnHidden
      footer={footer}
    >
      <div className={`${styles.scope} ${styles.stack} ${legacy.body}`} style={cssVars}>
        <div className={styles.stepsWrap}>
          <Steps
            size="small"
            current={step}
            responsive={false}
            items={[{ title: 'Файл' }, { title: 'Прогон' }, { title: 'Итог' }]}
          />
        </div>

        {error ? <Alert type="error" showIcon message={error} /> : null}

        {step === 0 ? (
          <div className={styles.stack}>
            <span>
              Скачайте таблицу из Google Sheets: Файл → Скачать → Microsoft Excel (.xlsx)
            </span>
            <Upload accept=".xlsx" maxCount={1} fileList={fileList} beforeUpload={pickFile} onRemove={() => setFile(null)}>
              <Button className={styles.touchBtn} icon={<UploadOutlined />}>
                Выбрать файл (.xlsx)
              </Button>
            </Upload>
            <span className={styles.muted}>Размер файла — до 15 МБ. Формулы и макросы не выполняются.</span>
          </div>
        ) : null}

        {step === 1 && preview ? (
          <LegacyPreviewStep
            preview={preview}
            directions={directions}
            onDirectionChange={(sheet, value) => setDirections((prev) => ({ ...prev, [sheet]: value }))}
            applyChanges={applyChanges}
            onApplyChangesChange={setApplyChanges}
          />
        ) : null}

        {step === 2 && result ? <LegacyResultStep result={result} /> : null}
      </div>
    </Modal>
  );
};
