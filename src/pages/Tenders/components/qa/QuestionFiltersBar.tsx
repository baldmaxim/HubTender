import { FC } from 'react';
import { Button, Input, Select } from 'antd';
import { ClearOutlined, SearchOutlined } from '@ant-design/icons';
import type { QaQuestionStatus } from '../../../../lib/api/tenderQa.types';
import {
  EMPTY_QUESTION_FILTERS,
  type IFilterOption,
  type IQuestionFilters,
  type QuestionKindFilter,
} from './questionFilters';
import { QUESTION_STATUS_META, QUESTION_STATUS_ORDER } from './statusMeta';
import styles from './qa.module.css';

interface IQuestionFiltersBarProps {
  value: IQuestionFilters;
  onChange: (next: IQuestionFilters) => void;
  sections: IFilterOption[];
  responsibles: IFilterOption[];
  packages: IFilterOption[];
}

const kindOptions: { value: QuestionKindFilter; label: string }[] = [
  { value: 'all', label: 'Все' },
  { value: 'ours', label: 'Наши вопросы' },
  { value: 'extra', label: 'Доп. вопросы' },
];

const statusOptions = QUESTION_STATUS_ORDER.map((s) => ({ value: s, label: QUESTION_STATUS_META[s].label }));

export const QuestionFiltersBar: FC<IQuestionFiltersBarProps> = ({
  value,
  onChange,
  sections,
  responsibles,
  packages,
}) => {
  const patch = (p: Partial<IQuestionFilters>) => onChange({ ...value, ...p });
  const dirty =
    value.query !== '' ||
    value.statuses.length > 0 ||
    value.section !== null ||
    value.responsibleId !== null ||
    value.packageId !== null ||
    value.kind !== 'all';

  return (
    <div className={styles.filters}>
      <Input
        className={styles.filterSearch}
        prefix={<SearchOutlined aria-hidden />}
        value={value.query}
        onChange={(e) => patch({ query: e.target.value })}
        allowClear
        placeholder="Поиск по тексту, номеру, шифру, ответу"
        aria-label="Поиск по вопросам"
      />
      <Select<QuestionKindFilter>
        className={styles.filterSelect}
        value={value.kind}
        options={kindOptions}
        onChange={(kind) => patch({ kind })}
        aria-label="Вид вопроса"
      />
      <Select<QaQuestionStatus[]>
        mode="multiple"
        className={styles.filterSelect}
        value={value.statuses}
        options={statusOptions}
        onChange={(statuses) => patch({ statuses })}
        maxTagCount="responsive"
        allowClear
        placeholder="Статус"
      />
      <Select
        className={styles.filterSelect}
        value={value.section}
        options={sections}
        onChange={(section) => patch({ section: section ?? null })}
        showSearch
        optionFilterProp="label"
        allowClear
        placeholder="Раздел"
      />
      <Select
        className={styles.filterSelect}
        value={value.responsibleId}
        options={responsibles}
        onChange={(responsibleId) => patch({ responsibleId: responsibleId ?? null })}
        showSearch
        optionFilterProp="label"
        allowClear
        placeholder="Ответственный"
      />
      {packages.length > 0 ? (
        <Select
          className={styles.filterSelect}
          value={value.packageId}
          options={packages}
          onChange={(packageId) => patch({ packageId: packageId ?? null })}
          allowClear
          placeholder="Пакет"
        />
      ) : null}
      {dirty ? (
        <Button icon={<ClearOutlined />} onClick={() => onChange(EMPTY_QUESTION_FILTERS)}>
          Сбросить
        </Button>
      ) : null}
    </div>
  );
};
