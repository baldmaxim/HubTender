import { useMemo } from 'react';
import type { FC } from 'react';
import { Form, Modal, Select, Typography } from 'antd';
import { TENDER_BSM_MIN_GROUP_SUM } from '../../../lib/api/tenderBsm';
import type { ITenderBsmRefreshScope } from '../../../lib/api/tenderBsm';
import type { ICostRefs } from '../hooks/useTenderBsm';
import styles from '../TenderBsm.module.css';

const { Paragraph } = Typography;

interface IFormValues {
  cost_category_id?: string;
  detail_cost_category_id?: string;
}

interface ITenderBsmRefreshModalProps {
  open: boolean;
  costRefs: ICostRefs;
  /** Предзаполнение: реальная детализация из фильтра затраты. */
  defaultDetailId?: string;
  /** Предзаполнение: название категории из фильтра категории. */
  defaultCategoryName?: string | null;
  confirmLoading: boolean;
  onCancel: () => void;
  onSubmit: (scope: ITenderBsmRefreshScope) => Promise<boolean>;
}

const MIN_SUM_TEXT = TENDER_BSM_MIN_GROUP_SUM.toLocaleString('ru-RU');

/** Выбор затраты, материалы которой подтягиваются из расчёта в БСМ. */
export const TenderBsmRefreshModal: FC<ITenderBsmRefreshModalProps> = ({
  open,
  costRefs,
  defaultDetailId,
  defaultCategoryName,
  confirmLoading,
  onCancel,
  onSubmit,
}) => {
  const [form] = Form.useForm<IFormValues>();

  const initialValues = useMemo<IFormValues>(() => {
    const detail = costRefs.details.find((d) => d.value === defaultDetailId);
    if (detail) return { cost_category_id: detail.categoryId, detail_cost_category_id: detail.value };
    const category = defaultCategoryName
      ? costRefs.categories.find((c) => c.label === defaultCategoryName)
      : undefined;
    return { cost_category_id: category?.value };
  }, [costRefs, defaultDetailId, defaultCategoryName]);

  const detailOptionsOf = (categoryId: string | undefined) =>
    costRefs.details
      .filter((d) => d.categoryId === categoryId)
      .map((d) => ({ value: d.value, label: d.label }));

  const handleOk = async () => {
    let values: IFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    if (!values.cost_category_id) return;
    const scope: ITenderBsmRefreshScope = values.detail_cost_category_id
      ? { cost_category_id: values.cost_category_id, detail_cost_category_id: values.detail_cost_category_id }
      : { cost_category_id: values.cost_category_id };
    if (await onSubmit(scope)) onCancel();
  };

  return (
    <Modal
      open={open}
      title="Обновить из расчёта"
      okText="Подтянуть"
      cancelText="Отмена"
      confirmLoading={confirmLoading}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnClose
      maskClosable={false}
      rootClassName={styles.modalRoot}
    >
      <Paragraph type="secondary">
        Добавятся материалы выбранной затраты с суммой больше {MIN_SUM_TEXT}{'\u00a0'}₽; материал с тем же
        наименованием и ценой, что уже есть в БСМ, не добавляется. У уже добавленных обновятся
        количество и число позиций. Правки, ручные и удалённые строки сохранятся.
      </Paragraph>
      <Form form={form} layout="vertical" preserve={false} initialValues={initialValues} requiredMark>
        <Form.Item
          name="cost_category_id"
          label="Категория затрат"
          rules={[{ required: true, message: 'Выберите категорию затрат' }]}
        >
          <Select
            showSearch
            allowClear
            placeholder="Выберите категорию"
            options={costRefs.categories}
            optionFilterProp="label"
            popupMatchSelectWidth={false}
            virtual={false}
            classNames={{ popup: { root: styles.filterPopup } }}
            onChange={() => form.setFieldValue('detail_cost_category_id', undefined)}
          />
        </Form.Item>
        <Form.Item noStyle shouldUpdate={(prev, next) => prev.cost_category_id !== next.cost_category_id}>
          {({ getFieldValue }) => {
            const categoryId = getFieldValue('cost_category_id') as string | undefined;
            return (
              <Form.Item name="detail_cost_category_id" label="Детализация">
                <Select
                  showSearch
                  allowClear
                  disabled={!categoryId}
                  placeholder="Все детализации категории"
                  options={detailOptionsOf(categoryId)}
                  optionFilterProp="label"
                  popupMatchSelectWidth={false}
                  virtual={false}
                  classNames={{ popup: { root: styles.filterPopup } }}
                />
              </Form.Item>
            );
          }}
        </Form.Item>
      </Form>
    </Modal>
  );
};
