import { FC, useEffect, useMemo, useState } from 'react';
import { Button, Image, Select, Space, Tag } from 'antd';
import { CheckOutlined } from '@ant-design/icons';
import type { IQaAnswer, IQaAttachmentMeta } from '../../../../lib/api/tenderQa.types';
import type { IQaImportRow } from '../../../../lib/api/tenderQaPackages.types';
import { useQaAttachmentBlobUrl } from './hooks/useQaAttachmentBlob';
import { IMPORT_DECISION_META, IMPORT_RESULT_META, buildQuestionOptions, packageOptions } from './importMeta';
import { isRowLocked, needsBinding, type IImportRowEditing } from './importRowTypes';
import { formatDate, truncate } from './qaFormat';
import { ANSWER_KIND_LABEL } from './statusMeta';
import styles from './qaPackages.module.css';

interface ICellProps {
  row: IQaImportRow;
  editing: IImportRowEditing;
}

const RowImage: FC<{ tenderNumber: string; image: IQaAttachmentMeta }> = ({ tenderNumber, image }) => {
  const { url, failed } = useQaAttachmentBlobUrl(tenderNumber, image.id);
  if (failed) return <span className={styles.muted}>{image.file_name}: превью недоступно</span>;
  if (!url) return <div className={styles.imageSlot}>Загрузка…</div>;
  return <Image src={url} alt={image.file_name} width={96} height={96} />;
};

/** Текст ответа (3 строки + раскрыть) и картинки строки. Только текст, без HTML. */
export const ImportAnswerCell: FC<ICellProps> = ({ row, editing }) => {
  const [expanded, setExpanded] = useState(false);
  const text = row.answer_text ?? '';
  const long = text.length > 160 || text.split('\n').length > 3;
  return (
    <div className={styles.cellStack}>
      {text ? (
        <span className={expanded ? styles.pre : styles.clamp3}>{text}</span>
      ) : (
        <span className={styles.muted}>Ответ пуст</span>
      )}
      {long ? (
        <Button type="link" size="small" onClick={() => setExpanded((v) => !v)}>
          {expanded ? 'Свернуть' : 'Развернуть'}
        </Button>
      ) : null}
      {row.images.length > 0 ? (
        <div className={styles.rowImages}>
          <Image.PreviewGroup>
            {row.images.map((img) =>
              img.inline ? (
                <RowImage key={img.id} tenderNumber={editing.tenderNumber} image={img} />
              ) : (
                <span key={img.id} className={styles.muted}>
                  {img.file_name}
                </span>
              ),
            )}
          </Image.PreviewGroup>
        </div>
      ) : null}
    </div>
  );
};

/** Что было в файле/письме: место, № и ID строки, текст вопроса заказчика. */
export const ImportSourceCell: FC<ICellProps> = ({ row }) => (
  <div className={styles.cellStack}>
    <span className={styles.muted}>{row.locator}</span>
    {row.form_no !== null || row.external_id ? (
      <span>
        {row.form_no !== null ? `№ ${row.form_no}` : ''}
        {row.form_no !== null && row.external_id ? ' · ' : ''}
        {row.external_id ? `ID ${row.external_id}` : ''}
      </span>
    ) : null}
    {row.question_text ? <span className={styles.clamp3}>{row.question_text}</span> : null}
    {row.ref_text ? <span className={styles.muted}>{row.ref_text}</span> : null}
  </div>
);

/** Предложенный вопрос (мультивыбор для общего ответа); варианты — кандидаты с оценкой первыми. */
export const ImportQuestionCell: FC<ICellProps> = ({ row, editing }) => {
  const options = useMemo(() => buildQuestionOptions(row, editing.questions), [row, editing.questions]);
  const busy = editing.busyIds.has(row.id);
  return (
    <div className={styles.cellStack}>
      <Select
        mode="multiple"
        className={styles.fullWidth}
        value={row.proposed_question_ids}
        options={options}
        loading={busy}
        disabled={busy || isRowLocked(row)}
        showSearch
        allowClear
        optionFilterProp="label"
        placeholder="Выберите вопрос"
        notFoundContent="Вопросов не найдено"
        onChange={(ids: string[]) =>
          editing.onPatch(row, {
            question_ids: ids,
            // Ответы выбираются у первого вопроса строки: при его смене «тот же ответ» устарел — сервер сам не сбрасывает.
            ...(row.merge_into_answer_id && ids[0] !== row.proposed_question_ids[0] ? { merge_into_answer_id: null } : {}),
          })
        }
      />
      {needsBinding(row) ? (
        <Button
          size="small"
          icon={<CheckOutlined />}
          disabled={busy || isRowLocked(row)}
          onClick={() => editing.onPatch(row, { question_ids: row.proposed_question_ids })}
        >
          Подтвердить привязку
        </Button>
      ) : null}
    </div>
  );
};

interface IMergeSelectProps extends ICellProps {
  disabled: boolean;
}

/** «Тот же ответ, что…»: ответы первого выбранного вопроса, грузятся при открытии списка. */
const MergeSelect: FC<IMergeSelectProps> = ({ row, editing, disabled }) => {
  const questionId = row.proposed_question_ids[0] ?? null;
  const [opened, setOpened] = useState(false);
  const [answers, setAnswers] = useState<IQaAnswer[]>([]);
  const [loading, setLoading] = useState(false);
  const { loadAnswers } = editing;
  const wantLoad = opened || row.merge_into_answer_id !== null;

  useEffect(() => {
    setAnswers([]);
    if (!questionId || !wantLoad) return undefined;
    let cancelled = false;
    setLoading(true);
    loadAnswers(questionId)
      .then((list) => {
        if (!cancelled) setAnswers(list);
      })
      .catch(() => undefined)
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [questionId, wantLoad, loadAnswers]);

  const options = answers.map((a) => ({
    value: a.id,
    label: `Ответ v${a.version_no} от ${formatDate(a.confirmed_at)}: ${truncate(a.text.replace(/\s+/g, ' '), 80)}`,
  }));
  if (row.merge_into_answer_id && !options.some((o) => o.value === row.merge_into_answer_id)) {
    options.push({ value: row.merge_into_answer_id, label: 'Выбранный ответ' });
  }

  return (
    <Select
      className={styles.fullWidth}
      value={row.merge_into_answer_id ?? undefined}
      options={options}
      loading={loading}
      disabled={disabled || !questionId}
      allowClear
      placeholder="Тот же ответ, что…"
      notFoundContent="У вопроса пока нет ответов"
      onOpenChange={(open) => open && setOpened(true)}
      onChange={(value?: string) => editing.onPatch(row, { merge_into_answer_id: value ?? null })}
    />
  );
};

/** Результат сопоставления, причина, пакет и состояние строки. */
export const ImportResultCell: FC<ICellProps> = ({ row, editing }) => {
  const meta = row.match_result ? IMPORT_RESULT_META[row.match_result] : null;
  const decisionMeta = row.decision === 'pending' ? null : IMPORT_DECISION_META[row.decision];
  const busy = editing.busyIds.has(row.id);
  const pkgOptions = packageOptions(editing.packages);
  if (row.package_id && !pkgOptions.some((o) => o.value === row.package_id)) {
    pkgOptions.push({ value: row.package_id, label: `Пакет № ${row.package_number ?? '?'}` });
  }
  return (
    <div className={styles.cellStack}>
      <Space size={4} wrap>
        {meta ? <Tag color={meta.color}>{meta.label}</Tag> : null}
        {decisionMeta ? <Tag color={decisionMeta.color}>{decisionMeta.label}</Tag> : null}
        {row.match_result && row.binding_confirmed ? <Tag color="blue">Привязано</Tag> : null}
      </Space>
      {row.match_reason ? <span className={styles.muted}>{row.match_reason}</span> : null}
      <Select
        className={styles.fullWidth}
        value={row.package_id ?? undefined}
        options={pkgOptions}
        disabled={busy || isRowLocked(row)}
        allowClear
        placeholder="Пакет"
        onChange={(value?: string) => editing.onPatch(row, { package_id: value ?? null })}
      />
    </div>
  );
};

/** Вид ответа, «тот же ответ», «Отложить»/«Пропустить». */
export const ImportControlsCell: FC<ICellProps> = ({ row, editing }) => {
  const busy = editing.busyIds.has(row.id);
  const locked = busy || isRowLocked(row);
  return (
    <div className={styles.cellStack}>
      <Select
        className={styles.fullWidth}
        value={row.answer_kind}
        options={[
          { value: 'full', label: ANSWER_KIND_LABEL.full },
          { value: 'partial', label: ANSWER_KIND_LABEL.partial },
        ]}
        disabled={locked}
        onChange={(value: 'full' | 'partial') => editing.onPatch(row, { answer_kind: value })}
      />
      <MergeSelect row={row} editing={editing} disabled={locked} />
      <Space wrap>
        <Button
          disabled={locked}
          onClick={() => editing.onPatch(row, { decision: row.decision === 'deferred' ? 'pending' : 'deferred' })}
        >
          {row.decision === 'deferred' ? 'Вернуть в работу' : 'Отложить'}
        </Button>
        <Button
          disabled={locked}
          onClick={() => editing.onPatch(row, { decision: row.decision === 'skipped' ? 'pending' : 'skipped' })}
        >
          {row.decision === 'skipped' ? 'Вернуть в работу' : 'Пропустить'}
        </Button>
      </Space>
    </div>
  );
};
