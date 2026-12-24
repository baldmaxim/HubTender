import { useMemo, useState } from 'react';
import type { FC } from 'react';
import { AutoComplete, Button, Form, Input, InputNumber, Modal, Popconfirm, Select, Typography, message } from 'antd';
import type {
  ITenderBsmCreatePayload,
  ITenderBsmItem,
  ITenderBsmUpdatePayload,
} from '../../../lib/api/tenderBsm';
import type { ICostOption } from '../hooks/useTenderBsm';
import { TenderBsmKpSelect } from './TenderBsmKpSelect';
import type { ITenderKpOption } from '../hooks/useTenderKpOptions';
import { priceFormatter, priceParser, withCurrentCostOption } from '../tenderBsmHelpers';
import styles from '../TenderBsm.module.css';

const { Text } = Typography;

interface IFormValues {
  name?: string;
  unit_code?: string;
  price_per_unit?: number;
  quote_link?: string;
  kp_file_id?: string | null;
  detail_cost_category_id?: string;
}

interface ITenderBsmItemModalProps {
  open: boolean;
  /** Строка для правки; null — режим добавления. */
  item: ITenderBsmItem | null;
  units: string[];
  costOptions: ICostOption[];
  kpOptions: ITenderKpOption[];
  kpLoading: boolean;
  /** Затрата по умолчанию при добавлении (активный фильтр). */
  defaultCostId?: string;
  onCancel: () => void;
  onCreate: (payload: ITenderBsmCreatePayload) => Promise<boolean>;
  onUpdate: (id: string, patch: ITenderBsmUpdatePayload) => Promise<boolean>;
  /** Есть — в футере режима правки показывается «Удалить». */
  onDelete?: (id: string) => Promise<boolean>;
}

/** Форма добавления/правки строки БСМ. */
export const TenderBsmItemModal: FC<ITenderBsmItemModalProps> = ({
  open,
  item,
  units,
  costOptions,
  kpOptions,
  kpLoading,
  defaultCostId,
  onCancel,
  onCreate,
  onUpdate,
  onDelete,
}) => {
  const [form] = Form.useForm<IFormValues>();
  const [saving, setSaving] = useState(false);
  const isEdit = item !== null;

  const initialValues = useMemo<IFormValues>(
    () =>
      item
        ? {
            name: item.name,
            unit_code: item.unit_code,
            price_per_unit: item.price_per_unit,
            quote_link: item.quote_link ?? '',
            kp_file_id: item.kp_file_id,
            detail_cost_category_id: item.detail_cost_category_id ?? undefined,
          }
        : { detail_cost_category_id: defaultCostId },
    [item, defaultCostId],
  );
  const unitOptions = useMemo(() => units.map((u) => ({ value: u })), [units]);
  const costSelectOptions = useMemo(
    () => (item ? withCurrentCostOption(costOptions, item) : costOptions),
    [costOptions, item],
  );

  const handleOk = async () => {
    let values: IFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    const name = (values.name ?? '').trim();
    const unit = (values.unit_code ?? '').trim();
    const link = (values.quote_link ?? '').trim();
    const price = values.price_per_unit ?? 0;
    setSaving(true);
    try {
      if (item) {
        const patch: ITenderBsmUpdatePayload = {};
        if (name !== item.name) patch.name = name;
        if (unit !== item.unit_code) patch.unit_code = unit;
        if (Math.round(price * 100) !== Math.round(item.price_per_unit * 100)) patch.price_per_unit = price;
        if (link !== (item.quote_link ?? '').trim()) patch.quote_link = link;
        const kpFileId = values.kp_file_id ?? null;
        if (kpFileId !== item.kp_file_id) patch.kp_file_id = kpFileId;
        const costId = values.detail_cost_category_id ?? null;
        if (costId !== item.detail_cost_category_id) patch.detail_cost_category_id = costId;
        if (Object.keys(patch).length === 0) {
          onCancel();
          return;
        }
        if (await onUpdate(item.id, patch)) {
          message.success('Строка сохранена');
          onCancel();
        }
      } else {
        const ok = await onCreate({
          name,
          unit_code: unit,
          price_per_unit: price,
          quote_link: link,
          detail_cost_category_id: values.detail_cost_category_id ?? '',
        });
        if (ok) {
          message.success('Строка добавлена');
          onCancel();
        }
      }
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    if (!item || !onDelete) return;
    if (await onDelete(item.id)) {
      message.success('Строка удалена');
      onCancel();
    }
  };

  const footer = (
    <div className={styles.modalFooter}>
      {isEdit && onDelete && (
        <Popconfirm
          title="Удалить строку?"
          okText="Удалить"
          cancelText="Отмена"
          okButtonProps={{ danger: true }}
          onConfirm={handleDelete}
        >
          <Button danger className={styles.modalDelete}>
            Удалить
          </Button>
        </Popconfirm>
      )}
      <Button onClick={onCancel}>Отмена</Button>
      <Button type="primary" loading={saving} onClick={handleOk}>
        {isEdit ? 'Сохранить' : 'Добавить'}
      </Button>
    </div>
  );

  return (
    <Modal
      open={open}
      title={isEdit ? 'Правка строки БСМ' : 'Добавить строку БСМ'}
      onCancel={onCancel}
      footer={footer}
      destroyOnClose
      maskClosable={false}
      rootClassName={styles.modalRoot}
    >
      <Form form={form} layout="vertical" preserve={false} initialValues={initialValues} requiredMark>
        <Form.Item
          name="name"
          label="Наименование материала"
          rules={[{ required: true, whitespace: true, message: 'Укажите наименование' }]}
        >
          <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} allowClear />
        </Form.Item>
        <Form.Item
          name="unit_code"
          label="Ед. изм."
          rules={[{ required: true, whitespace: true, message: 'Укажите единицу измерения' }]}
        >
          <AutoComplete
            allowClear
            options={unitOptions}
            filterOption={(input, option) => (option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
          />
        </Form.Item>
        <Form.Item
          name="price_per_unit"
          label="Цена за ед., ₽ (с доставкой)"
          rules={[{ required: true, type: 'number', message: 'Укажите цену' }]}
        >
          <InputNumber
            min={0}
            precision={2}
            controls={false}
            className={styles.fullWidth}
            formatter={priceFormatter}
            parser={priceParser}
          />
        </Form.Item>
        <Form.Item name="quote_link" label="Ссылка на КП">
          <Input allowClear />
        </Form.Item>
        {isEdit && (
          <Form.Item name="kp_file_id" label="КП портала">
            <TenderBsmKpSelect fallbackName={item.kp_file_name} options={kpOptions} loading={kpLoading} />
          </Form.Item>
        )}
        <Form.Item
          name="detail_cost_category_id"
          label="Затрата"
          extra={<Text type="secondary">Определяет раздел в выгрузке Excel; без затраты строка попадёт в «Прочие материалы»</Text>}
        >
          <Select showSearch allowClear options={costSelectOptions} optionFilterProp="label" placeholder="Без затраты" />
        </Form.Item>
      </Form>
    </Modal>
  );
};
