import { FC } from 'react';
import { Radio, Tag } from 'antd';
import type { IQaLegacySheet } from '../../../../lib/api/tenderQaLegacy.types';
import {
  formatLegacyDate,
  LEGACY_DIRECTION_LABEL,
  LEGACY_DIRECTION_OPTIONS,
  LEGACY_SHEET_KIND_LABEL,
  type LegacyDirectionChoice,
} from './legacyMeta';
import legacy from './qaLegacy.module.css';
import styles from './qaPackages.module.css';

interface ILegacySheetCardProps {
  sheet: IQaLegacySheet;
  /** Выбранное направление (только для direction_required). */
  direction: LegacyDirectionChoice;
  onDirectionChange: (value: LegacyDirectionChoice) => void;
}

const Stat: FC<{ name: string; value: number }> = ({ name, value }) => (
  <div className={legacy.stat}>
    <span className={legacy.statName}>{name}</span>
    <b>{value}</b>
  </div>
);

/** Карточка листа таблицы в предварительном прогоне: вид, шапка, числа, группы «Направлено…», сверка. */
export const LegacySheetCard: FC<ILegacySheetCardProps> = ({ sheet, direction, onDirectionChange }) => {
  const isQa = sheet.kind === 'qa';
  return (
    <div className={styles.card}>
      <div className={styles.cardHead}>
        <b className={styles.pre}>{sheet.sheet}</b>
        <Tag>{LEGACY_SHEET_KIND_LABEL[sheet.kind]}</Tag>
        {!sheet.direction_required && sheet.direction ? (
          <Tag color="blue">{LEGACY_DIRECTION_LABEL[sheet.direction]}</Tag>
        ) : null}
        <span className={styles.muted}>строка шапки: {sheet.header_row}</span>
      </div>

      <div className={legacy.stats}>
        {isQa ? <Stat name="Вопросов" value={sheet.questions} /> : null}
        {isQa ? <Stat name="Ответов" value={sheet.answers} /> : null}
        {isQa ? <Stat name="Решений" value={sheet.decisions} /> : null}
        {!isQa ? <Stat name="Уточнений" value={sheet.clarifications} /> : null}
        <Stat name="Пустых шаблонных строк" value={sheet.skipped_template_rows} />
        <Stat name="Строк-продолжений" value={sheet.continuation_rows} />
      </div>

      {sheet.groups.length > 0 ? (
        <div className={styles.stack}>
          {sheet.groups.map((g) => (
            <div key={g.index} className={legacy.group}>
              <Tag color={g.sent ? 'green' : 'default'}>{g.sent ? 'Направлено' : 'Не направлено'}</Tag>
              <span>{g.label || `Группа ${g.index}`}</span>
              {g.sent_date ? <span className={styles.muted}>{formatLegacyDate(g.sent_date)}</span> : null}
              <span className={styles.muted}>(строка {g.row})</span>
            </div>
          ))}
        </div>
      ) : null}

      <div className={styles.row}>
        <Tag color="green">новых: {sheet.new}</Tag>
        <Tag>без изменений: {sheet.unchanged}</Tag>
        <Tag color={sheet.changed > 0 ? 'orange' : 'default'}>изменённых: {sheet.changed}</Tag>
      </div>

      {sheet.kind === 'qa' && !sheet.direction_required && sheet.direction === 'incoming' ? (
        <span className={styles.muted}>Доп. вопросы — входящие, в очередь отправки не попадут</span>
      ) : null}

      {sheet.direction_required ? (
        <div className={styles.stack}>
          <span>Направление листа не определено — выберите:</span>
          <Radio.Group
            className={legacy.directionGroup}
            value={direction}
            onChange={(e) => onDirectionChange(e.target.value as LegacyDirectionChoice)}
          >
            {LEGACY_DIRECTION_OPTIONS.map((o) => (
              <Radio key={o.value} value={o.value}>
                {o.label}
              </Radio>
            ))}
          </Radio.Group>
        </div>
      ) : null}
    </div>
  );
};
