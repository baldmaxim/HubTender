import { FC } from 'react';
import { Button, Modal, Select, Switch } from 'antd';
import {
  EMPTY_QUESTION_FILTERS,
  type IFilterOption,
  type IQuestionFilters,
  type QuestionKindFilter,
} from './questionFilters';
import styles from './qaQuestions.module.css';
import formStyles from './qa.module.css';

interface IQuestionFiltersModalProps {
  open: boolean;
  onClose: () => void;
  value: IQuestionFilters;
  onChange: (next: IQuestionFilters) => void;
  sections: IFilterOption[];
  responsibles: IFilterOption[];
  packages: IFilterOption[];
}

const KIND_OPTIONS: { value: QuestionKindFilter; label: string }[] = [
  { value: 'all', label: 'Все' },
  { value: 'ours', label: 'Наши вопросы' },
  { value: 'extra', label: 'Доп. вопросы' },
];

/** Кнопка «Фильтры» тулбара: раздел, ответственный, пакет, вид, снятые вопросы. */
export const QuestionFiltersModal: FC<IQuestionFiltersModalProps> = ({
  open,
  onClose,
  value,
  onChange,
  sections,
  responsibles,
  packages,
}) => {
  const patch = (p: Partial<IQuestionFilters>) => onChange({ ...value, ...p });
  return (
    <Modal
      open={open}
      title="Фильтры"
      onCancel={onClose}
      footer={[
        <Button
          key="reset"
          onClick={() => onChange({ ...EMPTY_QUESTION_FILTERS, query: value.query, chip: value.chip })}
        >
          Сбросить
        </Button>,
        <Button key="ok" type="primary" onClick={onClose}>
          Готово
        </Button>,
      ]}
    >
      <div className={`${formStyles.panelScope} ${styles.filtersForm}`}>
        <label className={styles.formLabel}>
          Раздел
          <Select
            value={value.section}
            options={sections}
            onChange={(section) => patch({ section: section ?? null })}
            showSearch
            optionFilterProp="label"
            allowClear
            placeholder="Все разделы"
          />
        </label>
        <label className={styles.formLabel}>
          Ответственный
          <Select
            value={value.responsibleId}
            options={responsibles}
            onChange={(responsibleId) => patch({ responsibleId: responsibleId ?? null })}
            showSearch
            optionFilterProp="label"
            allowClear
            placeholder="Все"
          />
        </label>
        {packages.length > 0 ? (
          <label className={styles.formLabel}>
            Пакет
            <Select
              value={value.packageId}
              options={packages}
              onChange={(packageId) => patch({ packageId: packageId ?? null })}
              allowClear
              placeholder="Все пакеты"
            />
          </label>
        ) : null}
        <label className={styles.formLabel}>
          Вид
          <Select<QuestionKindFilter> value={value.kind} options={KIND_OPTIONS} onChange={(kind) => patch({ kind })} />
        </label>
        <label className={styles.switchRow}>
          <Switch checked={value.showWithdrawn} onChange={(showWithdrawn) => patch({ showWithdrawn })} />
          Показывать снятые вопросы
        </label>
      </div>
    </Modal>
  );
};
