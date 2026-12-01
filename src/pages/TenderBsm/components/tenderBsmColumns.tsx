import { Button, Popconfirm, Tag, Tooltip } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined } from '@ant-design/icons';
import type { ITenderBsmItem, ITenderBsmUpdatePayload } from '../../../lib/api/tenderBsm';
import { getMaterialTypeStyle } from '../../Bsm/utils/bsmStyles';
import { formatRu, formatRu2 } from '../../../utils/format/currency';
import { getItemCostLabel, getItemSum } from '../tenderBsmHelpers';
import { TenderBsmPriceCell, TenderBsmTextCell } from './TenderBsmEditableCells';
import styles from '../TenderBsm.module.css';

/** Ширина колонки с чекбоксами выбора (rowSelection.columnWidth). */
export const TENDER_BSM_SELECTION_WIDTH = 40;

/**
 * Сумма ширин колонок таблицы: 120+240+300+120+100+150+180+130+325+56 = 1721.
 * Плюс колонка чекбоксов — итоговый scroll.x.
 */
export const TENDER_BSM_TABLE_WIDTH = 1721 + TENDER_BSM_SELECTION_WIDTH;

interface IBuildColumnsParams {
  onUpdate: (id: string, patch: ITenderBsmUpdatePayload) => Promise<boolean>;
  onDelete: (id: string) => Promise<boolean>;
}

const center = { textAlign: 'center' as const };

/** Колонки таблицы БСМ по тендеру. Редактируемые ячейки неуправляемые: ключ сбрасывается ответом сервера. */
export const buildTenderBsmColumns = ({
  onUpdate,
  onDelete,
}: IBuildColumnsParams): ColumnsType<ITenderBsmItem> => [
  {
    title: 'Тип материала',
    dataIndex: 'material_type',
    key: 'material_type',
    width: 120,
    align: 'center',
    render: (_: unknown, record) => {
      if (!record.material_type) return <span>—</span>;
      const style = getMaterialTypeStyle(record.material_type);
      return (
        <Tag style={{ backgroundColor: style.backgroundColor, color: style.color, border: 'none', margin: 0, fontSize: 11 }}>
          {record.material_type}
        </Tag>
      );
    },
    sorter: (a, b) => (a.material_type ?? '').localeCompare(b.material_type ?? ''),
  },
  {
    title: 'Затрата',
    key: 'cost',
    width: 240,
    align: 'center',
    ellipsis: { showTitle: false },
    render: (_: unknown, record) => {
      const label = getItemCostLabel(record);
      return (
        <Tooltip title={label} placement="topLeft">
          <span className={styles.ellipsis}>{label}</span>
        </Tooltip>
      );
    },
    sorter: (a, b) => getItemCostLabel(a).localeCompare(getItemCostLabel(b), 'ru'),
  },
  {
    title: 'Наименование',
    dataIndex: 'name',
    key: 'name',
    width: 300,
    onHeaderCell: () => ({ style: center }),
    render: (_: unknown, record) => (
      <TenderBsmTextCell
        key={`${record.id}:name:${record.name}`}
        value={record.name}
        requiredLabel="Наименование"
        onSave={(name) => onUpdate(record.id, { name })}
      />
    ),
    sorter: (a, b) => a.name.localeCompare(b.name, 'ru'),
  },
  {
    title: 'Количество',
    dataIndex: 'quantity',
    key: 'quantity',
    width: 120,
    align: 'center',
    render: (_: unknown, record) => (record.quantity === null ? '—' : formatRu2(record.quantity)),
  },
  {
    title: 'Ед.изм.',
    dataIndex: 'unit_code',
    key: 'unit_code',
    width: 100,
    align: 'center',
    render: (_: unknown, record) => (
      <TenderBsmTextCell
        key={`${record.id}:unit:${record.unit_code}`}
        value={record.unit_code}
        requiredLabel="Единица измерения"
        onSave={(unit_code) => onUpdate(record.id, { unit_code })}
      />
    ),
  },
  {
    title: 'Цена за ед.',
    dataIndex: 'price_per_unit',
    key: 'price_per_unit',
    width: 150,
    align: 'center',
    render: (_: unknown, record) => (
      <TenderBsmPriceCell
        key={`${record.id}:price:${record.price_per_unit}`}
        value={record.price_per_unit}
        onSave={(price_per_unit) => onUpdate(record.id, { price_per_unit })}
      />
    ),
    sorter: (a, b) => a.price_per_unit - b.price_per_unit,
  },
  {
    title: 'Сумма',
    key: 'sum',
    width: 180,
    align: 'center',
    render: (_: unknown, record) => {
      const sum = getItemSum(record);
      return sum === null ? '—' : formatRu(sum);
    },
    sorter: (a, b) => (getItemSum(a) ?? -1) - (getItemSum(b) ?? -1),
  },
  {
    title: 'Кол-во позиций',
    dataIndex: 'usage_count',
    key: 'usage_count',
    width: 130,
    align: 'center',
    render: (_: unknown, record) => (record.is_manual ? '—' : record.usage_count),
    sorter: (a, b) => (a.is_manual ? -1 : a.usage_count) - (b.is_manual ? -1 : b.usage_count),
  },
  {
    title: 'Ссылка на КП',
    dataIndex: 'quote_link',
    key: 'quote_link',
    width: 325,
    align: 'center',
    render: (_: unknown, record) => (
      <TenderBsmTextCell
        key={`${record.id}:link:${record.quote_link ?? ''}`}
        value={record.quote_link ?? ''}
        placeholder="Введите ссылку"
        withLink
        onSave={(quote_link) => onUpdate(record.id, { quote_link })}
      />
    ),
  },
  {
    title: '',
    key: 'actions',
    width: 56,
    align: 'center',
    render: (_: unknown, record) => (
      <Popconfirm
        title="Удалить строку?"
        okText="Удалить"
        cancelText="Отмена"
        okButtonProps={{ danger: true }}
        onConfirm={() => onDelete(record.id)}
      >
        <Button type="text" danger size="small" icon={<DeleteOutlined />} aria-label="Удалить строку" />
      </Popconfirm>
    ),
  },
];
