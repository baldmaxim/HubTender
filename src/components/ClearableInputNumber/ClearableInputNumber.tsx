import { useRef } from 'react';
import type { ComponentRef, MouseEvent } from 'react';
import { InputNumber } from 'antd';
import type { InputNumberProps } from 'antd';
import { CloseCircleFilled } from '@ant-design/icons';
import styles from './ClearableInputNumber.module.css';

type ClearableInputNumberProps = InputNumberProps<number> & {
  /** Вызывается по нажатию крестика; родитель сам решает, чем заменить значение. */
  onClear: () => void;
  /** aria-label крестика, например «Очистить стоимость ЗОС». */
  clearLabel: string;
};

/**
 * antd InputNumber с крестиком «Очистить». Крестик виден только у непустого поля,
 * не `disabled` и не `readOnly`. Стрелки ± отключены: справа место занято крестиком.
 */
export const ClearableInputNumber = ({
  onClear,
  clearLabel,
  className,
  value,
  disabled,
  readOnly,
  ...rest
}: ClearableInputNumberProps) => {
  const inputRef = useRef<ComponentRef<typeof InputNumber>>(null);
  const hasValue = value !== null && value !== undefined && String(value) !== '';
  const showClear = hasValue && !disabled && !readOnly;

  // mousedown не должен уводить фокус из поля.
  const keepFocus = (e: MouseEvent<HTMLButtonElement>) => e.preventDefault();

  const handleClear = () => {
    onClear();
    inputRef.current?.focus();
  };

  return (
    <div className={styles.wrap}>
      <InputNumber<number>
        {...rest}
        ref={inputRef}
        value={value}
        disabled={disabled}
        readOnly={readOnly}
        controls={false}
        className={`${styles.field} ${className ?? ''}`}
      />
      {showClear && (
        <button
          type="button"
          className={styles.clear}
          aria-label={clearLabel}
          onMouseDown={keepFocus}
          onClick={handleClear}
        >
          <CloseCircleFilled />
        </button>
      )}
    </div>
  );
};
