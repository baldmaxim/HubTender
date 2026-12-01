/**
 * Таблица коммерческих стоимостей позиций
 */

import { useEffect, useMemo, useState } from 'react';
import { Table, Typography, Tag, Empty } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { PositionWithCommercialCost } from '../types';
import { formatCommercialCost } from '../../../utils/markupCalculator';
import { computeCommerceTotals } from '../utils/computeCommerceTotals';

const { Text } = Typography;
const TABLE_SCROLL_X = 1840;
/** Ширина для ландшафтного fit-оверлея: TABLE_SCROLL_X минус скрытая в fit колонка «Примечание» (200). */
export const COMMERCE_TABLE_FIT_WIDTH = 1640;

function getTableScrollY(): number {
  if (typeof window === 'undefined') {
    return 600;
  }

  return Math.max(window.innerHeight - 360, 320);
}

interface CommerceTableProps {
  positions: PositionWithCommercialCost[];
  selectedTenderId: string | undefined;
  onNavigateToPosition: (positionId: string) => void;
  referenceTotal: number;
  insuranceTotal?: number;
  /** Флаг «Распределить во все строки». false → доля страхования по строкам = 0. */
  distributeToRows?: boolean;
  /** ЗОС («Содействие ГП в получении ЗОС») — уже с учётом флага (0 → не показывается). */
  zosTotal?: number;
  /** Флаг ЗОС «Распределить во все строки». false → доля ЗОС по строкам = 0. */
  zosDistributeToRows?: boolean;
  /** Для ландшафтного оверлея: без внутреннего скролла и виртуализации (вписывается масштабом). */
  fitToScreen?: boolean;
}

export default function CommerceTable({
  positions,
  selectedTenderId,
  onNavigateToPosition,
  referenceTotal,
  insuranceTotal = 0,
  distributeToRows = true,
  zosTotal = 0,
  zosDistributeToRows = true,
  fitToScreen = false,
}: CommerceTableProps) {
  const [tableScrollY, setTableScrollY] = useState(getTableScrollY);

  useEffect(() => {
    if (typeof window === 'undefined') {
      return undefined;
    }

    const handleResize = () => {
      setTableScrollY(getTableScrollY());
    };

    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, []);

  const summary = useMemo(
    () => computeCommerceTotals(positions, insuranceTotal, referenceTotal, zosTotal),
    [insuranceTotal, positions, referenceTotal, zosTotal],
  );

  // Доля страхования на позицию.
  // Если у позиции есть pre-computed insurance_share (приходит из общего
  // pipeline для тендеров с сохранённым перераспределением) — используем её,
  // числа совпадают с CR. Иначе fallback на пропорциональное разнесение по
  // raw work_cost_total (live-calc tender без снимка).
  const insShare = (pos: PositionWithCommercialCost) => {
    // Разнесение выключено → доля страхования по строкам = 0 (страхование остаётся
    // только в скалярном итоге, см. computeCommerceTotals / «Финансовые показатели»).
    if (!distributeToRows) return 0;
    if (pos.insurance_share != null) return pos.insurance_share;
    // Отрицательные позиции страхование не получают: вес = max(0, работы).
    return summary.totalWorksPositive > 0
      ? insuranceTotal * (Math.max(0, pos.work_cost_total || 0) / summary.totalWorksPositive)
      : 0;
  };

  // Доля ЗОС на позицию — зеркало insShare, но под своим флагом.
  const zosShare = (pos: PositionWithCommercialCost) => {
    if (!zosDistributeToRows) return 0;
    if (pos.zos_share != null) return pos.zos_share;
    return summary.totalWorksPositive > 0
      ? zosTotal * (Math.max(0, pos.work_cost_total || 0) / summary.totalWorksPositive)
      : 0;
  };

  // В ландшафтном fit-режиме (под transform:scale) колонку-примечание и парную
  // ячейку итога убираем, иначе число ячеек итога расходится с видимыми колонками.
  const showNote = !fitToScreen;

  const columns: ColumnsType<PositionWithCommercialCost> = [
    {
      title: 'Наименование',
      key: 'work_name',
      width: 350,
      render: (_, record) => {
        const isLeaf = record.is_leaf ?? true;
        const itemNoColor = isLeaf ? '#52c41a' : '#ff7875';
        const paddingLeft = record.is_additional ? 20 : 0;

        return (
          <div
            style={{
              paddingLeft,
              cursor: isLeaf ? 'pointer' : 'default',
            }}
            onClick={() => {
              if (isLeaf && selectedTenderId) {
                onNavigateToPosition(record.id);
              }
            }}
          >
            <div style={{ fontWeight: 500 }}>
              {record.is_additional ? (
                <Tag color="orange" style={{ marginRight: 8 }}>
                  ДОП
                </Tag>
              ) : record.position_number ? (
                <Tag color="blue" style={{ marginRight: 8 }}>
                  {record.position_number}
                </Tag>
              ) : null}
              {record.item_no && (
                <span style={{ marginRight: 8, color: itemNoColor, fontWeight: 600 }}>
                  {record.item_no}
                </span>
              )}
              <span
                style={{
                  textDecoration: isLeaf ? 'underline' : 'none',
                  fontWeight: isLeaf ? undefined : 700,
                  fontFamily: isLeaf ? undefined : 'Georgia, "Times New Roman", serif',
                }}
              >
                {record.work_name}
              </span>
            </div>
          </div>
        );
      },
    },
    {
      title: 'Кол-во',
      key: 'volume',
      width: 100,
      render: (_, record) => {
        const gpVolume = record.manual_volume || 0;
        const clientVolume = record.volume || 0;
        const volumesMatch = gpVolume === clientVolume && gpVolume > 0;

        return (
          <div>
            <div style={{ color: volumesMatch ? '#ff4d4f' : undefined, fontWeight: volumesMatch ? 600 : undefined }}>
              {gpVolume} {record.unit_code || ''}
            </div>
            <div style={{ fontSize: '11px', color: '#999' }}>
              {clientVolume} {record.unit_code || ''}
            </div>
          </div>
        );
      },
    },
    {
      title: 'Цена за единицу',
      key: 'per_unit',
      width: 150,
      align: 'right',
      render: (_, record) => {
        if (!record.manual_volume || record.manual_volume === 0) return '-';
        const perUnit = (record.commercial_total || 0) / record.manual_volume;
        return (
          <Text type="secondary">
            {formatCommercialCost(perUnit)}
          </Text>
        );
      },
    },
    {
      title: 'Цена за единицу материалов, Руб.',
      key: 'per_unit_material',
      width: 130,
      align: 'right',
      render: (_, record) => {
        if (!record.manual_volume || record.manual_volume === 0) return '-';
        const perUnitMaterial = (record.material_cost_total || 0) / record.manual_volume;
        return (
          <Text type="secondary" style={{ color: '#1890ff' }}>
            {formatCommercialCost(perUnitMaterial)}
          </Text>
        );
      },
    },
    {
      title: 'Цена за единицу работ, Руб.',
      key: 'per_unit_work',
      width: 130,
      align: 'right',
      render: (_, record) => {
        if (!record.manual_volume || record.manual_volume === 0) return '-';
        const perUnitWork = ((record.work_cost_total || 0) + insShare(record) + zosShare(record)) / record.manual_volume;
        return (
          <Text type="secondary" style={{ color: '#52c41a' }}>
            {formatCommercialCost(perUnitWork)}
          </Text>
        );
      },
    },
    {
      title: 'Базовая стоимость',
      key: 'base_total',
      width: 140,
      align: 'right',
      render: (_, record) => (
        <Text>{formatCommercialCost(record.base_total || 0)}</Text>
      ),
    },
    {
      title: 'Итого материалов (КП), руб',
      key: 'material_cost_total',
      width: 160,
      align: 'right',
      render: (_, record) => {
        const materialCost = record.material_cost_total || 0;
        const total = record.commercial_total || 0;
        const percentage = total !== 0 ? ((materialCost / total) * 100).toFixed(1) : '0.0';

        return (
          <div>
            <Text>{formatCommercialCost(materialCost)}</Text>
            <div style={{ fontSize: '10px', color: '#1890ff', fontWeight: 500 }}>
              ({percentage}%)
            </div>
          </div>
        );
      },
    },
    {
      title: 'Итого работ (КП), руб',
      key: 'work_cost_total',
      width: 160,
      align: 'right',
      render: (_, record) => {
        const workCost = (record.work_cost_total || 0) + insShare(record) + zosShare(record);
        const total = (record.commercial_total || 0) + insShare(record) + zosShare(record);
        const percentage = total !== 0 ? ((workCost / total) * 100).toFixed(1) : '0.0';

        return (
          <div>
            <Text>{formatCommercialCost(workCost)}</Text>
            <div style={{ fontSize: '10px', color: '#52c41a', fontWeight: 500 }}>
              ({percentage}%)
            </div>
          </div>
        );
      },
    },
    {
      title: 'Коммерческая стоимость',
      key: 'commercial_total',
      width: 160,
      align: 'right',
      render: (_, record) => (
        <Text strong style={{ color: '#52c41a' }}>
          {formatCommercialCost((record.commercial_total || 0) + insShare(record) + zosShare(record))}
        </Text>
      ),
    },
    {
      title: 'Коэфф.',
      key: 'markup',
      width: 100,
      align: 'center',
      render: (_, record) => {
        const coefficient = record.markup_percentage || 1;
        const color = coefficient > 1 ? 'green' : coefficient < 1 ? 'red' : 'default';
        return (
          <Tag color={color}>
            {coefficient.toFixed(4)}
          </Tag>
        );
      },
    },
    {
      title: 'Примечание ГП',
      dataIndex: 'manual_note',
      key: 'manual_note',
      width: 200,
      responsive: ['lg'],
    },
  ];

  return (
    <Table
      columns={showNote ? columns : columns.slice(0, -1)}
      dataSource={positions}
      rowKey="id"
      size="small"
      locale={{
        emptyText: <Empty description="Нет позиций заказчика" />
      }}
      pagination={false}
      scroll={fitToScreen ? undefined : { x: TABLE_SCROLL_X, y: tableScrollY }}
      virtual={!fitToScreen}
      summary={fitToScreen ? undefined : () => {
        const markupColor = summary.totalMarkupCoefficient > 1 ? 'green' : summary.totalMarkupCoefficient < 1 ? 'red' : 'default';
        const baseColor = summary.baseTotalMatches ? '#52c41a' : '#ff4d4f';

        return (
          <Table.Summary {...(fitToScreen ? {} : { fixed: true })}>
            <Table.Summary.Row>
              <Table.Summary.Cell index={0} colSpan={5}>
                <Text strong>Итого:</Text>
              </Table.Summary.Cell>
              <Table.Summary.Cell index={5} align="right">
                <Text strong style={{ color: baseColor }}>{formatCommercialCost(summary.totalBase)}</Text>
              </Table.Summary.Cell>
              <Table.Summary.Cell index={6} align="right">
                <div>
                  <Text strong>{formatCommercialCost(summary.totalMaterials)}</Text>
                  <div style={{ fontSize: '10px', color: '#1890ff', fontWeight: 500 }}>
                    ({summary.materialPercent}%)
                  </div>
                </div>
              </Table.Summary.Cell>
              <Table.Summary.Cell index={7} align="right">
                <div>
                  <Text strong>{formatCommercialCost(summary.totalWorksWithIns)}</Text>
                  <div style={{ fontSize: '10px', color: '#52c41a', fontWeight: 500 }}>
                    ({summary.workPercent}%)
                  </div>
                </div>
              </Table.Summary.Cell>
              <Table.Summary.Cell index={8} align="right">
                <Text strong style={{ color: '#52c41a' }}>
                  {formatCommercialCost(summary.totalCommercialWithIns)}
                </Text>
              </Table.Summary.Cell>
              <Table.Summary.Cell index={9} align="center">
                <Tag color={markupColor}>
                  {summary.totalMarkupCoefficient.toFixed(4)}
                </Tag>
              </Table.Summary.Cell>
              {showNote && <Table.Summary.Cell index={10} />}
            </Table.Summary.Row>
            {insuranceTotal > 0 && (
              <Table.Summary.Row style={{ background: 'rgba(16,185,129,0.08)' }}>
                <Table.Summary.Cell index={0} colSpan={7}>
                  <Text strong style={{ color: '#10b981' }}>в т.ч. Страхование от судимостей:</Text>
                </Table.Summary.Cell>
                <Table.Summary.Cell index={7} align="right">
                  <Text strong style={{ color: '#10b981' }} />
                </Table.Summary.Cell>
                <Table.Summary.Cell index={8} align="right">
                  <Text strong style={{ color: '#10b981' }}>
                    {formatCommercialCost(insuranceTotal)}
                  </Text>
                </Table.Summary.Cell>
                <Table.Summary.Cell index={9} />
                {showNote && <Table.Summary.Cell index={10} />}
              </Table.Summary.Row>
            )}
            {zosTotal > 0 && (
              <Table.Summary.Row style={{ background: 'rgba(16,185,129,0.08)' }}>
                <Table.Summary.Cell index={0} colSpan={7}>
                  <Text strong style={{ color: '#10b981' }}>в т.ч. Содействие Генподрядчика Заказчику в получении ЗОС:</Text>
                </Table.Summary.Cell>
                <Table.Summary.Cell index={7} align="right">
                  <Text strong style={{ color: '#10b981' }} />
                </Table.Summary.Cell>
                <Table.Summary.Cell index={8} align="right">
                  <Text strong style={{ color: '#10b981' }}>
                    {formatCommercialCost(zosTotal)}
                  </Text>
                </Table.Summary.Cell>
                <Table.Summary.Cell index={9} />
                {showNote && <Table.Summary.Cell index={10} />}
              </Table.Summary.Row>
            )}
          </Table.Summary>
        );
      }}
    />
  );
}
