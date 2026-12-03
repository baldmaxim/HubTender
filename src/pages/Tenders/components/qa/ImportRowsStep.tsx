import { FC, useCallback, useMemo, useRef, useState } from 'react';
import { Alert, App, Button, Select, Space } from 'antd';
import { CheckOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../../../hooks/useIsMobile';
import { fetchQaQuestion, getQaErrorInfo } from '../../../../lib/api/tenderQa';
import type { IQaAnswer } from '../../../../lib/api/tenderQa.types';
import { confirmQaImportRows, fetchQaImport, patchQaImportRow } from '../../../../lib/api/tenderQaImports';
import type {
  IQaConfirmResult,
  IQaImportRow,
  IQaImportRowPatch,
  IQaPackage,
  IQaSource,
  QaMatchResult,
} from '../../../../lib/api/tenderQaPackages.types';
import { IMPORT_RESULT_META, IMPORT_RESULT_ORDER } from './importMeta';
import { needsBinding, type IImportRowEditing } from './importRowTypes';
import { ImportRowsTable } from './ImportRowsTable';
import type { IQaSectionContext } from './qaSectionTypes';
import styles from './qaPackages.module.css';

const CONFIRM_CHUNK = 1000;
/** Сколько привязок подтверждаем параллельно при массовом подтверждении. */
const BINDING_CHUNK = 5;

/** Строки, отмеченные по умолчанию: ожидают решения и привязаны (точные или выбранные вручную). */
const defaultSelection = (rows: IQaImportRow[]): string[] =>
  rows.filter((r) => r.decision === 'pending' && r.binding_confirmed).map((r) => r.id);

interface IImportRowsStepProps {
  ctx: IQaSectionContext;
  source: IQaSource;
  initialRows: IQaImportRow[];
  packages: IQaPackage[];
  packageNote?: string;
  /** Подтверждение выполнено — обновить историю загрузок и пакеты. */
  onConfirmed: () => void;
}

/** Шаг 3: предпросмотр строк, правка привязки, подтверждение выбранных. */
export const ImportRowsStep: FC<IImportRowsStepProps> = ({
  ctx,
  source,
  initialRows,
  packages,
  packageNote,
  onConfirmed,
}) => {
  const { message } = App.useApp();
  const { screens } = useIsMobile();
  const { tenderNumber } = ctx;

  const [rows, setRows] = useState<IQaImportRow[]>(initialRows);
  const [selected, setSelected] = useState<string[]>(() => defaultSelection(initialRows));
  const [filter, setFilter] = useState<QaMatchResult | 'all'>('all');
  const [busyIds, setBusyIds] = useState<ReadonlySet<string>>(new Set());
  const [confirming, setConfirming] = useState(false);
  const [binding, setBinding] = useState(false);
  const [summary, setSummary] = useState<IQaConfirmResult | null>(null);
  const answersCache = useRef(new Map<string, Promise<IQaAnswer[]>>());

  const questions = useMemo(() => ctx.questions.filter((q) => q.direction === 'outgoing'), [ctx.questions]);

  const loadAnswers = useCallback(
    (questionId: string): Promise<IQaAnswer[]> => {
      const cached = answersCache.current.get(questionId);
      if (cached) return cached;
      const promise = fetchQaQuestion(tenderNumber, questionId).then((card) => card.answers);
      answersCache.current.set(questionId, promise);
      promise.catch(() => answersCache.current.delete(questionId));
      return promise;
    },
    [tenderNumber],
  );

  const setBusy = (id: string, busy: boolean) =>
    setBusyIds((prev) => {
      const next = new Set(prev);
      if (busy) next.add(id);
      else next.delete(id);
      return next;
    });

  const handlePatch = useCallback(
    (row: IQaImportRow, patch: IQaImportRowPatch) => {
      setBusy(row.id, true);
      return patchQaImportRow(tenderNumber, source.id, row.id, patch)
        .then((updated) => {
          setRows((prev) => prev.map((r) => (r.id === updated.id ? updated : r)));
          setSelected((prev) => {
            const next = new Set(prev);
            if (updated.decision !== 'pending') next.delete(updated.id);
            else if (patch.question_ids) {
              if (updated.binding_confirmed) next.add(updated.id);
              else next.delete(updated.id);
            }
            return Array.from(next);
          });
        })
        .catch((err: unknown) => message.error(getQaErrorInfo(err).message))
        .finally(() => setBusy(row.id, false));
    },
    [tenderNumber, source.id, message],
  );

  const editing: IImportRowEditing = useMemo(
    () => ({ tenderNumber, questions, packages, busyIds, onPatch: handlePatch, loadAnswers }),
    [tenderNumber, questions, packages, busyIds, handlePatch, loadAnswers],
  );

  const counts = useMemo(() => {
    const map = new Map<QaMatchResult, number>();
    rows.forEach((r) => r.match_result && map.set(r.match_result, (map.get(r.match_result) ?? 0) + 1));
    return map;
  }, [rows]);

  const visibleRows = useMemo(
    () => (filter === 'all' ? rows : rows.filter((r) => r.match_result === filter)),
    [rows, filter],
  );

  // Строки «Нужна проверка»: вопрос подобран по тексту, привязка не подтверждена.
  const bindingRows = useMemo(() => visibleRows.filter(needsBinding), [visibleRows]);
  const needBindingTotal = useMemo(() => rows.filter(needsBinding).length, [rows]);

  const selectableIds = useMemo(
    () => new Set(rows.filter((r) => r.decision !== 'confirmed').map((r) => r.id)),
    [rows],
  );
  const selectedValid = useMemo(() => selected.filter((id) => selectableIds.has(id)), [selected, selectableIds]);
  const selectedSet = useMemo(() => new Set(selectedValid), [selectedValid]);

  // Подтверждаем предложенную привязку у видимых строк пачками; handlePatch сам добавляет строки в выбор.
  const handleConfirmBindings = async () => {
    setBinding(true);
    try {
      for (let i = 0; i < bindingRows.length; i += BINDING_CHUNK) {
        const chunk = bindingRows.slice(i, i + BINDING_CHUNK);
        await Promise.all(chunk.map((r) => handlePatch(r, { question_ids: r.proposed_question_ids })));
      }
    } finally {
      setBinding(false);
    }
  };

  const handleConfirm = async () => {
    if (selectedValid.length === 0) return;
    setConfirming(true);
    try {
      const total: IQaConfirmResult = { created: 0, merged: 0, versions: 0, skipped: 0, skipped_rows: [] };
      for (let i = 0; i < selectedValid.length; i += CONFIRM_CHUNK) {
        const part = await confirmQaImportRows(tenderNumber, source.id, selectedValid.slice(i, i + CONFIRM_CHUNK));
        total.created += part.created;
        total.merged += part.merged;
        total.versions += part.versions;
        total.skipped += part.skipped;
        total.skipped_rows.push(...part.skipped_rows);
      }
      setSummary(total);
      answersCache.current.clear();
      const detail = await fetchQaImport(tenderNumber, source.id);
      setRows(detail.rows);
      setSelected(defaultSelection(detail.rows));
      await ctx.reloadQuestions();
      onConfirmed();
    } catch (err) {
      message.error(getQaErrorInfo(err).message);
    } finally {
      setConfirming(false);
    }
  };

  const filterOptions = [
    { value: 'all', label: `Все (${rows.length})` },
    ...IMPORT_RESULT_ORDER.filter((k) => counts.has(k)).map((k) => ({
      value: k,
      label: `${IMPORT_RESULT_META[k].label} (${counts.get(k)})`,
    })),
  ];

  return (
    <div className={`${styles.stack} ${styles.clipX}`}>
      {packageNote ?<Alert type="info" showIcon message={packageNote} /> : null}
      {summary ? (
        <Alert
          type="success"
          showIcon
          className={styles.summary}
          message={`Создано ${summary.created}, присоединено ${summary.merged}, новых версий ${summary.versions}, пропущено ${summary.skipped}`}
          description={
            summary.skipped_rows.length > 0 ? (
              <ul className={styles.itemList}>
                {summary.skipped_rows.map((s) => {
                  const row = rows.find((r) => r.id === s.row_id);
                  return (
                    <li key={s.row_id}>
                      {row ? `${row.locator}: ` : ''}
                      {s.reason}
                    </li>
                  );
                })}
              </ul>
            ) : undefined
          }
        />
      ) : null}

      {needBindingTotal > 0 ? (
        <Alert
          type="warning"
          showIcon
          message={`Строк «Нужна проверка»: ${needBindingTotal}. Вопрос подобран по тексту — проверьте его в колонке «Вопрос» и нажмите «Подтвердить привязку» (в строке или сверху — для всех), затем «Подтвердить выбранные».`}
        />
      ) : null}

      <div className={styles.row}>
        <Select
          className={styles.grow}
          value={filter}
          options={filterOptions}
          onChange={(v: QaMatchResult | 'all') => setFilter(v)}
          aria-label="Фильтр по результату"
        />
        <Space wrap>
          {bindingRows.length > 0 ? (
            <Button
              icon={<CheckOutlined />}
              loading={binding}
              disabled={confirming}
              onClick={() => void handleConfirmBindings()}
            >
              Подтвердить привязку ({bindingRows.length})
            </Button>
          ) : null}
          <Button
            type="primary"
            icon={<CheckOutlined />}
            loading={confirming}
            disabled={selectedValid.length === 0 || binding}
            onClick={() => void handleConfirm()}
          >
            Подтвердить выбранные ({selectedValid.length})
          </Button>
        </Space>
      </div>

      <ImportRowsTable
        rows={visibleRows}
        cards={!screens.xl}
        editing={editing}
        selected={selectedSet}
        onSelectionChange={setSelected}
      />
    </div>
  );
};
