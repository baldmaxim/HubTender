import { FC, useMemo } from 'react';
import { Alert, Checkbox } from 'antd';
import type { IQaLegacyPreview } from '../../../../lib/api/tenderQaLegacy.types';
import { LegacyReasonList, type ILegacyReasonEntry } from './LegacyReasonList';
import { LegacySheetCard } from './LegacySheetCard';
import type { LegacyDirectionChoice } from './legacyMeta';
import styles from './qaPackages.module.css';

interface ILegacyPreviewStepProps {
  preview: IQaLegacyPreview;
  directions: Record<string, LegacyDirectionChoice>;
  onDirectionChange: (sheet: string, value: LegacyDirectionChoice) => void;
  applyChanges: boolean;
  onApplyChangesChange: (value: boolean) => void;
}

/** Шаг 2: предварительный прогон (без записи) — листы, спорные строки, изменения. */
export const LegacyPreviewStep: FC<ILegacyPreviewStepProps> = ({
  preview,
  directions,
  onDirectionChange,
  applyChanges,
  onApplyChangesChange,
}) => {
  const { sheets, totals } = preview;
  const sheetNames = useMemo(() => sheets.map((s) => s.sheet), [sheets]);

  const disputed = useMemo<ILegacyReasonEntry[]>(
    () => preview.disputed.map((d, i) => ({ id: `d${i}`, sheet: d.sheet, row: d.row, text: d.reason })),
    [preview.disputed],
  );
  const changed = useMemo<ILegacyReasonEntry[]>(
    () =>
      preview.changed_items.map((c, i) => ({ id: `c${i}-${c.key}`, sheet: c.sheet, row: c.row, text: c.what })),
    [preview.changed_items],
  );

  return (
    <div className={styles.stack}>
      <Alert type="info" showIcon message="Предварительный прогон — в TenderHUB ничего не записано" />
      <span className={styles.muted}>
        Итого: вопросов {totals.questions}, ответов {totals.answers}, решений {totals.decisions}, уточнений{' '}
        {totals.clarifications}; новых {totals.new}, без изменений {totals.unchanged}, изменённых {totals.changed}.
      </span>

      {sheets.map((sheet) => (
        <LegacySheetCard
          key={sheet.sheet}
          sheet={sheet}
          direction={directions[sheet.sheet] ?? 'skip'}
          onDirectionChange={(value) => onDirectionChange(sheet.sheet, value)}
        />
      ))}

      <LegacyReasonList title="Спорные строки" entries={disputed} sheets={sheetNames} />
      <LegacyReasonList title="Что изменилось в таблице" entries={changed} sheets={sheetNames} />

      <Checkbox
        checked={applyChanges}
        disabled={totals.changed === 0}
        onChange={(e) => onApplyChangesChange(e.target.checked)}
      >
        Применить изменения из таблицы ({totals.changed} {totals.changed === 1 ? 'запись' : 'записей'})
      </Checkbox>
      <span className={styles.muted}>
        Исторические вопросы не попадут в новый пакет без решения координатора.
      </span>
    </div>
  );
};
