import { useState } from 'react';
import type { FC } from 'react';
import { Button, Card, Col, Row, Tooltip, Typography, theme } from 'antd';
import type { CSSProperties } from 'react';
import { DeploymentUnitOutlined } from '@ant-design/icons';
import { ClearableInputNumber } from '../../../components/ClearableInputNumber/ClearableInputNumber';
import styles from './ZosBlock.module.css';

const { Text } = Typography;

interface IZosBlockProps {
  amount: number;
  distributeToRows: boolean;
  disabled: boolean;
  onAmountChange: (value: number) => void;
  onToggleDistribute: () => void;
}

// Те же форматтер/парсер, что у ценовых полей страницы: пробел — разделитель тысяч, запятая — десятичный.
const numFmt = (v: number | string | undefined) =>
  String(v ?? '').replace(/\B(?=(\d{3})+(?!\d))/g, '\u00a0').replace('.', ',');
const numParse = (v: string | undefined) =>
  String(v ?? '').replace(/\u00a0/g, '').replace(/\s/g, '').replace(',', '.') as unknown as number;

const fmt = (n: number) => Math.round(n).toLocaleString('ru-RU');

const TOOLTIP_ON =
  'Сумма ЗОС раскидывается во все строки заказчика на «Перераспределении» и «Форме КП» пропорционально стоимости работ. Нажмите, чтобы отключить.';
const TOOLTIP_OFF =
  'Сумма ЗОС НЕ раскидывается в строки заказчика, но входит в итог на странице «Финансовые показатели». Нажмите, чтобы включить распределение.';

/** Блок «Расчёт стоимости ЗОС»: сумма вручную + тумблер разнесения по строкам. */
export const ZosBlock: FC<IZosBlockProps> = ({
  amount,
  distributeToRows,
  disabled,
  onAmountChange,
  onToggleDistribute,
}) => {
  const { token } = theme.useToken();
  // Пустое поле = 0: после очистки показываем пустое поле, а не «0,00».
  const [cleared, setCleared] = useState(false);

  // Цвета темы — через CSS-переменные модуля (значения динамические, зависят от темы).
  const cssVars = {
    '--zos-accent': token.colorSuccess,
    '--zos-accent-bg': token.colorSuccessBg,
    '--zos-muted': token.colorTextSecondary,
  } as CSSProperties;

  return (
    <div className={styles.block} style={cssVars}>
      <Text strong className={styles.title}>Расчёт стоимости ЗОС</Text>
      <Row gutter={[16, 12]}>
        <Col xs={24} sm={8} lg={5} className={styles.col}>
          <Card
            size="small"
            className={`${styles.card} ${styles.inputCard}`}
            title={<Text type="secondary" className={styles.cardTitle}>Стоимость ЗОС, ₽</Text>}
          >
            <ClearableInputNumber
              value={cleared && amount === 0 ? null : amount}
              onChange={(v) => {
                setCleared(v === null);
                onAmountChange(v ?? 0);
              }}
              onClear={() => {
                setCleared(true);
                onAmountChange(0);
              }}
              clearLabel="Очистить стоимость ЗОС"
              disabled={disabled}
              min={0}
              precision={2}
              placeholder="0"
              formatter={numFmt}
              parser={numParse}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8} lg={5} className={styles.col}>
          <Card
            size="small"
            className={`${styles.card} ${styles.totalCard}`}
            title={<Text className={styles.totalTitle}>Итого ЗОС</Text>}
          >
            <Text className={styles.totalValue}>{fmt(amount)} ₽</Text>
            <Text type="secondary" className={styles.hint}>
              В «Финансовых показателях»: «Содействие Генподрядчика Заказчику в получении ЗОС»
            </Text>
          </Card>
        </Col>
        <Col xs={24} sm={8} lg={14} className={styles.toggleCol}>
          <Tooltip title={distributeToRows ? TOOLTIP_ON : TOOLTIP_OFF}>
            <Button
              className={styles.toggle}
              type={distributeToRows ? 'primary' : 'default'}
              icon={<DeploymentUnitOutlined />}
              onClick={onToggleDistribute}
              disabled={disabled}
            >
              Распределить во все строки
            </Button>
          </Tooltip>
        </Col>
      </Row>
    </div>
  );
};
