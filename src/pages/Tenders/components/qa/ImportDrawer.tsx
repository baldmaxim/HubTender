import { FC, useEffect, useState } from 'react';
import { Alert, App, Button, Drawer, Result, Skeleton, Steps } from 'antd';
import { LeftOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import { getQaErrorInfo } from '../../../../lib/api/tenderQa';
import { fetchQaImport } from '../../../../lib/api/tenderQaImports';
import { fetchQaPackages } from '../../../../lib/api/tenderQaPackages';
import type {
  IQaImportResult,
  IQaImportRow,
  IQaPackage,
  IQaSource,
  IQaXlsxUpload,
} from '../../../../lib/api/tenderQaPackages.types';
import { useQaCssVars } from './hooks/useQaCssVars';
import { ImportParseStep } from './ImportParseStep';
import { ImportRowsStep } from './ImportRowsStep';
import { ImportSourceStep } from './ImportSourceStep';
import type { IQaSectionContext } from './qaSectionTypes';
import styles from './qaPackages.module.css';

type ImportStep = 0 | 1 | 2;

interface IImportDrawerProps {
  open: boolean;
  ctx: IQaSectionContext;
  /** Открыть существующий источник сразу на шаге 3 (из «Загрузок»); null — начать с шага 1. */
  sourceId: string | null;
  onClose: () => void;
  /** Загрузка/подтверждение изменили данные — обновить «Загрузки» и «Пакеты». */
  onChanged: () => void;
}

interface IRowsState {
  source: IQaSource;
  rows: IQaImportRow[];
  packageNote?: string;
}

/** «Загрузить ответы»: 1) источник, 2) разбор Excel, 3) предпросмотр и подтверждение. */
export const ImportDrawer: FC<IImportDrawerProps> = ({ open, ctx, sourceId, onClose, onChanged }) => {
  const { message } = App.useApp();
  const { isMobile } = useIsMobile();
  const cssVars = useQaCssVars();
  const { tenderNumber } = ctx;

  const [step, setStep] = useState<ImportStep>(0);
  const [upload, setUpload] = useState<IQaXlsxUpload | null>(null);
  const [rowsState, setRowsState] = useState<IRowsState | null>(null);
  const [rowsVersion, setRowsVersion] = useState(0);
  const [packages, setPackages] = useState<IQaPackage[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Сброс при открытии: либо чистый мастер, либо загрузка существующего источника.
  useEffect(() => {
    if (!open) return undefined;
    let cancelled = false;
    setStep(0);
    setUpload(null);
    setRowsState(null);
    setError(null);
    setPackages([]);
    fetchQaPackages(tenderNumber)
      .then((list) => {
        if (!cancelled) setPackages(list);
      })
      .catch(() => undefined);
    if (sourceId) {
      setLoading(true);
      fetchQaImport(tenderNumber, sourceId)
        .then((detail) => {
          if (cancelled) return;
          setRowsState({ source: detail.source, rows: detail.rows });
          setRowsVersion((v) => v + 1);
          setStep(2);
        })
        .catch((err: unknown) => {
          if (!cancelled) setError(getQaErrorInfo(err).message);
        })
        .finally(() => {
          if (!cancelled) setLoading(false);
        });
    }
    return () => {
      cancelled = true;
    };
  }, [open, sourceId, tenderNumber]);

  const showRows = (state: IRowsState) => {
    setRowsState(state);
    setRowsVersion((v) => v + 1);
    setStep(2);
    onChanged();
  };

  const handleXlsx = async (result: IQaXlsxUpload) => {
    setUpload(result);
    if (!result.duplicate) {
      onChanged();
      setStep(1);
      return;
    }
    // Повтор того же файла: открываем прежний разбор, а если разбора ещё не было — шаг 2.
    setLoading(true);
    try {
      const detail = await fetchQaImport(tenderNumber, result.source.id);
      if (detail.rows.length > 0) showRows({ source: detail.source, rows: detail.rows, packageNote: result.package_note });
      else setStep(1);
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
      setStep(1);
    } finally {
      setLoading(false);
    }
  };

  const handleEmail = (result: IQaImportResult) =>
    showRows({ source: result.source, rows: result.rows, packageNote: result.package_note });

  const handleParsed = (result: IQaImportResult) =>
    showRows({ source: result.source, rows: result.rows, packageNote: result.package_note });

  const stepItems = [{ title: 'Источник' }, { title: 'Разбор' }, { title: 'Проверка' }];

  return (
    <Drawer
      open={open}
      onClose={onClose}
      width={isMobile ? '100%' : 'min(1280px, 100vw)'}
      title="Загрузить ответы"
      destroyOnHidden
    >
      <div className={`${styles.scope} ${styles.stack}`} style={cssVars}>
        <div className={styles.stepsWrap}>
          <Steps size="small" current={step} items={stepItems} responsive={false} />
        </div>

        {step === 2 && upload ? (
          <div>
            <Button icon={<LeftOutlined />} onClick={() => setStep(1)}>
              К выбору листа и колонок
            </Button>
          </div>
        ) : null}

        {loading ? <Skeleton active paragraph={{ rows: 6 }} /> : null}
        {error ? <Result status="warning" title="Не удалось открыть загрузку" subTitle={error} /> : null}

        {!loading && !error && step === 0 ? (
          <ImportSourceStep
            tenderNumber={tenderNumber}
            packages={packages}
            onXlsx={(result) => void handleXlsx(result)}
            onEmail={handleEmail}
          />
        ) : null}

        {!loading && step === 1 && upload ? (
          <ImportParseStep tenderNumber={tenderNumber} upload={upload} packages={packages} onParsed={handleParsed} />
        ) : null}

        {!loading && step === 2 && rowsState && rowsState.rows.length === 0 ? (
          <Alert
            type="info"
            showIcon
            message="В этом источнике ещё нет разобранных строк. Для Excel загрузите тот же файл повторно — откроется выбор листа и колонок."
          />
        ) : null}

        {!loading && step === 2 && rowsState ? (
          <ImportRowsStep
            key={`${rowsState.source.id}-${rowsVersion}`}
            ctx={ctx}
            source={rowsState.source}
            initialRows={rowsState.rows}
            packages={packages}
            packageNote={rowsState.packageNote}
            onConfirmed={onChanged}
          />
        ) : null}
      </div>
    </Drawer>
  );
};
