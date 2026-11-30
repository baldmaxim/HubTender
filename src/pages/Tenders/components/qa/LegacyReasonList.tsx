import { FC, useMemo, useState } from 'react';
import { Button, Select } from 'antd';
import { DownOutlined, UpOutlined } from '@ant-design/icons';
import legacy from './qaLegacy.module.css';
import styles from './qaPackages.module.css';

export interface ILegacyReasonEntry {
  id: string;
  sheet: string;
  row: number;
  text: string;
}

interface ILegacyReasonListProps {
  title: string;
  entries: ILegacyReasonEntry[];
  sheets: string[];
}

const ALL = '__all__';

/** Сворачиваемый список «лист, строка, причина» с фильтром по листу (спорные строки, изменения). */
export const LegacyReasonList: FC<ILegacyReasonListProps> = ({ title, entries, sheets }) => {
  const [open, setOpen] = useState(false);
  const [sheet, setSheet] = useState<string>(ALL);

  const shown = useMemo(() => (sheet === ALL ? entries : entries.filter((e) => e.sheet === sheet)), [entries, sheet]);
  if (entries.length === 0) return null;

  return (
    <div className={styles.stack}>
      <Button
        className={legacy.toggleBtn}
        type="text"
        icon={open ? <UpOutlined /> : <DownOutlined />}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {title} ({entries.length})
      </Button>
      {open ? (
        <>
          {sheets.length > 1 ? (
            <Select
              className={styles.fullWidth}
              value={sheet}
              onChange={setSheet}
              options={[{ value: ALL, label: 'Все листы' }, ...sheets.map((s) => ({ value: s, label: s }))]}
              aria-label="Фильтр по листу"
            />
          ) : null}
          <ul className={legacy.reasonList}>
            {shown.map((e) => (
              <li key={e.id} className={legacy.reasonItem}>
                <b>{e.sheet}</b>, строка {e.row} — {e.text}
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
};
