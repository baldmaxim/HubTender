import { memo, useRef, useState } from 'react';
import type { FC } from 'react';
import { Input, InputNumber, message } from 'antd';
import { LinkOutlined } from '@ant-design/icons';
import { isHttpUrl, priceFormatter, priceParser } from '../tenderBsmHelpers';
import styles from '../TenderBsm.module.css';

interface ITextCellProps {
  value: string;
  placeholder?: string;
  /** Пустое значение не сохраняем: предупреждение и сброс. */
  requiredLabel?: string;
  /** Показывать ссылку-иконку, если значение — URL. */
  withLink?: boolean;
  onSave: (value: string) => Promise<boolean>;
}

/**
 * Неуправляемая ячейка-текст: сохранение по blur и Enter (Enter → blur).
 * Ремоунт Input (nonce) — единственный способ сбросить значение antd Input.
 */
export const TenderBsmTextCell: FC<ITextCellProps> = memo(
  ({ value, placeholder, requiredLabel, withLink = false, onSave }) => {
    const [nonce, setNonce] = useState(0);

    const commit = async (raw: string) => {
      const next = raw.trim();
      if (next === value.trim()) return;
      if (requiredLabel && !next) {
        message.warning(`${requiredLabel} не может быть пустым`);
        setNonce((n) => n + 1);
        return;
      }
      const ok = await onSave(next);
      if (!ok) setNonce((n) => n + 1);
    };

    return (
      <div className={styles.cellEdit}>
        <Input
          key={nonce}
          size="small"
          allowClear
          defaultValue={value}
          placeholder={placeholder}
          onBlur={(e) => void commit(e.target.value)}
          onPressEnter={(e) => e.currentTarget.blur()}
        />
        {withLink && isHttpUrl(value) && (
          <a
            className={styles.linkIcon}
            href={value.trim()}
            target="_blank"
            rel="noopener noreferrer"
            aria-label="Открыть ссылку"
          >
            <LinkOutlined />
          </a>
        )}
      </div>
    );
  },
);
TenderBsmTextCell.displayName = 'TenderBsmTextCell';

interface INameCellProps {
  value: string;
  requiredLabel: string;
  onSave: (value: string) => Promise<boolean>;
}

/** Переводы строк в наименовании не нужны: заменяем пробелом. */
const normalizeName = (raw: string): string => raw.replace(/\s*[\r\n]+\s*/g, ' ').trim();

/**
 * Наименование: многострочное поле с переносом по словам (autoSize до 4 строк).
 * Enter (в т.ч. с Shift) не вставляет перенос, а сохраняет; сохранение по blur.
 */
export const TenderBsmNameCell: FC<INameCellProps> = memo(({ value, requiredLabel, onSave }) => {
  const [nonce, setNonce] = useState(0);

  const commit = async (raw: string) => {
    const next = normalizeName(raw);
    if (next === normalizeName(value)) return;
    if (!next) {
      message.warning(`${requiredLabel} не может быть пустым`);
      setNonce((n) => n + 1);
      return;
    }
    const ok = await onSave(next);
    if (!ok) setNonce((n) => n + 1);
  };

  return (
    <div className={styles.cellEdit}>
      <Input.TextArea
        key={nonce}
        size="small"
        allowClear
        autoSize={{ minRows: 1, maxRows: 4 }}
        defaultValue={value}
        onBlur={(e) => void commit(e.target.value)}
        onPressEnter={(e) => {
          if (e.nativeEvent.isComposing) return;
          e.preventDefault();
          e.currentTarget.blur();
        }}
      />
    </div>
  );
});
TenderBsmNameCell.displayName = 'TenderBsmNameCell';

interface IPriceCellProps {
  value: number;
  onSave: (value: number) => Promise<boolean>;
}

/** Ячейка цены: число берём из onChange (ref), сравниваем в копейках. */
export const TenderBsmPriceCell: FC<IPriceCellProps> = memo(({ value, onSave }) => {
  const [nonce, setNonce] = useState(0);
  const currentRef = useRef<number | null>(value);

  const commit = async () => {
    const raw = currentRef.current;
    if (raw === null || !Number.isFinite(raw)) {
      message.warning('Цена не может быть пустой');
      currentRef.current = value;
      setNonce((n) => n + 1);
      return;
    }
    const next = Math.round(raw * 100) / 100;
    if (Math.round(next * 100) === Math.round(value * 100)) return;
    const ok = await onSave(next);
    if (!ok) {
      currentRef.current = value;
      setNonce((n) => n + 1);
    }
  };

  return (
    <InputNumber
      key={nonce}
      size="small"
      className={styles.priceInput}
      min={0}
      precision={2}
      controls={false}
      defaultValue={value}
      formatter={priceFormatter}
      parser={priceParser}
      onChange={(v) => {
        currentRef.current = v === null || v === '' ? null : Number(v);
      }}
      onBlur={() => void commit()}
      onPressEnter={(e) => e.currentTarget.blur()}
    />
  );
});
TenderBsmPriceCell.displayName = 'TenderBsmPriceCell';
