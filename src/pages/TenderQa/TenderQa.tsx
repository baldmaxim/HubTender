import { CSSProperties, FC, useCallback, useMemo } from 'react';
import { Empty, Select, Spin, theme } from 'antd';
import { useSearchParams } from 'react-router-dom';
import { useUnsavedGuard } from '../Tenders/components/qa/hooks/useUnsavedGuard';
import { UnsavedGuardProvider } from '../Tenders/components/qa/UnsavedGuardProvider';
import { renderLegacyImportAction } from '../Tenders/components/qa/renderLegacyImportAction';
import { TenderQaWithTools } from '../Tenders/components/qa/TenderQaWithTools';
import type { IQaTenderMeta, TQaSegment } from '../Tenders/components/qa/qaSectionTypes';
import { useQaTenderOptions } from './useQaTenderOptions';
import styles from './TenderQa.module.css';

const SEGMENTS: TQaSegment[] = ['questions', 'clarifications', 'packages', 'imports'];

const parseSegment = (value: string | null): TQaSegment =>
  SEGMENTS.find((s) => s === value) ?? 'questions';

/**
 * Страница «Вопросы и уточнения» (/tender-qa?tender=<номер>&tab=questions|clarifications|packages|imports).
 * Тендер и сегмент живут в адресе: ссылка с другим тендером пересоздаёт вкладку (identityParam), выбор
 * тендера в шапке и переключение сегментов меняют адрес внутри вкладки.
 */
const TenderQaPage: FC = () => {
  const { token } = theme.useToken();
  const guard = useUnsavedGuard();
  const [searchParams, setSearchParams] = useSearchParams();
  const tender = searchParams.get('tender') ?? '';
  const segment = parseSegment(searchParams.get('tab'));
  const { options, loading } = useQaTenderOptions();

  const current = useMemo(() => options.find((o) => o.number === tender) ?? null, [options, tender]);
  const selectOptions = useMemo(() => {
    const rows = options.map((o) => ({
      value: o.number,
      label: `${o.number} — ${o.latest.title}`,
      search: `${o.number} ${o.latest.title} ${o.latest.client_name}`.toLowerCase(),
    }));
    // Номер из ссылки, которого нет среди расчётных тендеров (расчёт не загружен): всё равно открываем.
    if (tender && !current) rows.unshift({ value: tender, label: tender, search: tender.toLowerCase() });
    return rows;
  }, [options, tender, current]);

  const tenderMeta = useMemo<IQaTenderMeta>(
    () => ({
      title: current?.latest.title ?? '',
      clientName: current?.latest.client_name ?? '',
      calcTenderId: current?.latest.id ?? null,
    }),
    [current],
  );

  const selectTender = useCallback(
    (number: string | undefined) => guard(() => setSearchParams(number ? { tender: number } : {})),
    [setSearchParams, guard],
  );
  const selectSegment = useCallback(
    (next: TQaSegment) => guard(() => setSearchParams({ tender, tab: next }, { replace: true })),
    [setSearchParams, tender, guard],
  );

  return (
    <div className={styles.page} style={{ '--tqa-muted': token.colorTextSecondary } as CSSProperties}>
      <div className={styles.head}>
        <Select
          className={styles.select}
          value={tender || undefined}
          options={selectOptions}
          onChange={selectTender}
          loading={loading}
          showSearch
          filterOption={(input, option) => (option?.search ?? '').includes(input.trim().toLowerCase())}
          allowClear
          placeholder="Выберите тендер (номер или название)"
          aria-label="Тендер"
        />
        {current ? (
          <>
            <div className={styles.info}>
              <span className={styles.title}>{current.latest.title}</span>
              <span className={styles.muted}>{current.latest.client_name}</span>
            </div>
            {current.qaFormLink || current.tzLink ? (
              <div className={styles.links}>
                {current.qaFormLink ? (
                  <a href={current.qaFormLink} target="_blank" rel="noopener noreferrer">
                    Исходная таблица вопросов (Google)
                  </a>
                ) : null}
                {current.tzLink ? (
                  <a href={current.tzLink} target="_blank" rel="noopener noreferrer">
                    Исходная таблица уточнений (Google)
                  </a>
                ) : null}
              </div>
            ) : null}
          </>
        ) : null}
      </div>

      <div className={styles.content}>
        {!tender ? (
          <div className={styles.hint}>
            <Empty description="Выберите тендер, чтобы увидеть его вопросы и уточнения" />
          </div>
        ) : loading ? (
          <div className={styles.hint}>
            <Spin />
          </div>
        ) : (
          <TenderQaWithTools
            key={tender}
            tenderNumber={tender}
            tenderMeta={tenderMeta}
            segment={segment}
            onSegmentChange={selectSegment}
            renderLegacyAction={renderLegacyImportAction}
          />
        )}
      </div>
    </div>
  );
};

/** Страница в охране несохранённых полей (решение СУ-10, ответ заказчика): смена тендера и вкладки спрашивает. */
const TenderQa: FC = () => (
  <UnsavedGuardProvider>
    <TenderQaPage />
  </UnsavedGuardProvider>
);

export default TenderQa;
