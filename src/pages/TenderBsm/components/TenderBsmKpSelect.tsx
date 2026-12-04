import { memo, useMemo, useState } from 'react';
import type { FC } from 'react';
import { Select } from 'antd';
import type { ITenderKpOption } from '../hooks/useTenderKpOptions';
import styles from '../TenderBsm.module.css';

interface IKpSelectProps {
  /** id файла КП; null/undefined — не выбран (совместим с Form.Item). */
  value?: string | null;
  /** Имя из строки: показывается, если файла нет в списке (удалён или список не загружен). */
  fallbackName?: string | null;
  options: ITenderKpOption[];
  loading?: boolean;
  onChange?: (value: string | null) => void;
}

const filterKp = (input: string, option?: ITenderKpOption): boolean => {
  const q = input.trim().toLowerCase();
  return !q || `${option?.label ?? ''} ${option?.folder ?? ''}`.toLowerCase().includes(q);
};

/** Выбор файла КП портала (поиск по имени файла и разделу). */
export const TenderBsmKpSelect: FC<IKpSelectProps> = ({ value, fallbackName, options, loading, onChange }) => {
  const list = useMemo<ITenderKpOption[]>(() => {
    if (!value || options.some((o) => o.value === value)) return options;
    return [...options, { value, label: fallbackName || value, folder: '' }];
  }, [options, value, fallbackName]);

  const empty = !loading && list.length === 0;

  return (
    <Select<string, ITenderKpOption>
      className={styles.kpSelect}
      classNames={{ popup: { root: styles.filterPopup } }}
      size="small"
      showSearch
      allowClear
      popupMatchSelectWidth={false}
      placeholder={empty ? 'Нет КП на портале' : 'Выбрать КП'}
      disabled={empty}
      loading={loading}
      value={value ?? undefined}
      options={list}
      filterOption={filterKp}
      optionRender={(option) => (
        <div>
          <div>{option.data.label}</div>
          {option.data.folder && <div className={styles.kpFolder}>{option.data.folder}</div>}
        </div>
      )}
      onChange={(next) => onChange?.(next ?? null)}
    />
  );
};

interface IKpCellProps {
  value: string | null;
  fallbackName: string | null;
  options: ITenderKpOption[];
  loading: boolean;
  onSave: (kpFileId: string | null) => Promise<boolean>;
}

/** Ячейка таблицы: сохраняет выбор сразу, на время запроса показывает загрузку. */
export const TenderBsmKpCell: FC<IKpCellProps> = memo(({ value, fallbackName, options, loading, onSave }) => {
  const [saving, setSaving] = useState(false);

  const handleChange = async (next: string | null) => {
    setSaving(true);
    try {
      await onSave(next);
    } finally {
      setSaving(false);
    }
  };

  return (
    <TenderBsmKpSelect
      value={value}
      fallbackName={fallbackName}
      options={options}
      loading={loading || saving}
      onChange={(next) => void handleChange(next)}
    />
  );
});
TenderBsmKpCell.displayName = 'TenderBsmKpCell';
