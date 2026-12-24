import { memo, useRef, useState } from 'react';
import type { FC, KeyboardEvent } from 'react';
import { Select } from 'antd';
import type { ITenderBsmItem, ITenderBsmUpdatePayload } from '../../../lib/api/tenderBsm';
import type { ICostOption } from '../hooks/useTenderBsm';
import { getItemCostLabel, withCurrentCostOption } from '../tenderBsmHelpers';
import styles from '../TenderBsm.module.css';

interface ITenderBsmCostCellProps {
  record: ITenderBsmItem;
  costOptions: ICostOption[];
  onUpdate: (id: string, patch: ITenderBsmUpdatePayload) => Promise<boolean>;
}

// Tab в открытом списке antd выбирает подсвеченную затрату. Здесь уход с поля не должен сохранять:
// событие до Select не пропускаем, фокус уходит штатно и ячейка закрывается по blur.
const keepTabFromSelect = (event: KeyboardEvent) => {
  if (event.key === 'Tab') event.stopPropagation();
};

/** Ячейка «Затрата»: текст, по клику — выбор из справочника с немедленным сохранением. */
export const TenderBsmCostCell: FC<ITenderBsmCostCellProps> = memo(({ record, costOptions, onUpdate }) => {
  const [editing, setEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);
  const label = getItemCostLabel(record);

  // Пока идёт запрос, не закрываем: должна быть видна загрузка.
  const close = () => {
    if (!savingRef.current) setEditing(false);
  };

  const save = async (next: string | null) => {
    if (savingRef.current) return;
    if (next === record.detail_cost_category_id) {
      setEditing(false);
      return;
    }
    savingRef.current = true;
    setSaving(true);
    try {
      await onUpdate(record.id, { detail_cost_category_id: next });
    } finally {
      savingRef.current = false;
      setSaving(false);
      setEditing(false);
    }
  };

  if (!editing) {
    return (
      <button
        type="button"
        className={styles.costButton}
        aria-label={`Изменить затрату: ${label}`}
        onClick={() => setEditing(true)}
      >
        <span className={styles.wrapText}>{label}</span>
      </button>
    );
  }

  return (
    <div onKeyDownCapture={keepTabFromSelect}>
      <Select<string>
        className={styles.costSelect}
        classNames={{ popup: { root: styles.filterPopup } }}
        popupMatchSelectWidth={false}
        virtual={false}
        size="small"
        autoFocus
        defaultOpen
        showSearch
        allowClear
        optionFilterProp="label"
        placeholder="Без затраты"
        aria-label="Затрата"
        loading={saving}
        disabled={saving}
        value={record.detail_cost_category_id ?? undefined}
        options={withCurrentCostOption(costOptions, record)}
        // onSelect, а не onChange: он срабатывает и при выборе того же значения — ячейку надо закрыть.
        onSelect={(next: string) => void save(next)}
        onClear={() => void save(null)}
        onBlur={close}
        onKeyDown={(event) => {
          if (event.key === 'Escape') close();
        }}
      />
    </div>
  );
});
TenderBsmCostCell.displayName = 'TenderBsmCostCell';
