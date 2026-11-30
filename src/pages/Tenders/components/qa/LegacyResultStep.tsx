import { FC } from 'react';
import { Alert, Result } from 'antd';
import type { IQaLegacyApplyResult, IQaLegacyCounts } from '../../../../lib/api/tenderQaLegacy.types';
import legacy from './qaLegacy.module.css';
import styles from './qaPackages.module.css';

const COUNT_LABELS: { key: keyof IQaLegacyCounts; label: string }[] = [
  { key: 'questions', label: 'Вопросов' },
  { key: 'answers', label: 'Ответов' },
  { key: 'clarifications', label: 'Уточнений' },
  { key: 'packages', label: 'Пакетов' },
  { key: 'attachments', label: 'Вложений' },
];

const CountsBlock: FC<{ title: string; counts: IQaLegacyCounts }> = ({ title, counts }) => (
  <div className={styles.card}>
    <b>{title}</b>
    <div className={legacy.stats}>
      {COUNT_LABELS.map(({ key, label }) => (
        <div key={key} className={legacy.stat}>
          <span className={legacy.statName}>{label}</span>
          <b>{counts[key]}</b>
        </div>
      ))}
    </div>
  </div>
);

/** Шаг 3: фактические числа записи, пропущенные листы и записи с причинами. */
export const LegacyResultStep: FC<{ result: IQaLegacyApplyResult }> = ({ result }) => (
  <div className={styles.stack}>
    <Result status="success" title="Перенос выполнен" />
    <CountsBlock title="Создано" counts={result.created} />
    <CountsBlock title="Обновлено" counts={result.updated} />
    <div className={styles.row}>
      <span>Без изменений: <b>{result.unchanged}</b></span>
      <span>Оставлено на проверку: <b>{result.left_for_review}</b></span>
    </div>

    {result.skipped_sheets.length > 0 ? (
      <Alert
        type="warning"
        showIcon
        message={`Пропущено листов: ${result.skipped_sheets.length}`}
        description={
          <ul className={legacy.reasonList}>
            {result.skipped_sheets.map((s) => (
              <li key={s.sheet}>
                <b>{s.sheet}</b> — {s.reason}
              </li>
            ))}
          </ul>
        }
      />
    ) : null}

    {result.skipped_items.length > 0 ? (
      <Alert
        type="warning"
        showIcon
        message={`Изменения не применены: ${result.skipped_items.length}`}
        description={
          <ul className={legacy.reasonList}>
            {result.skipped_items.map((s) => (
              <li key={s.key}>
                <b>{s.key}</b> — {s.reason}
              </li>
            ))}
          </ul>
        }
      />
    ) : null}
  </div>
);
