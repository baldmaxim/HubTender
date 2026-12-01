import type { FC } from 'react';
import { Button, Input, Popconfirm, Select, Tooltip } from 'antd';
import {
  DeleteOutlined,
  FileExcelOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import styles from '../TenderBsm.module.css';

export interface IExpenseOption {
  value: string;
  label: string;
}

interface ITenderBsmToolbarProps {
  categoryOptions: IExpenseOption[];
  categoryFilter: string | null;
  onCategoryChange: (value: string | null) => void;
  expenseOptions: IExpenseOption[];
  expenseFilter: string | null;
  onExpenseChange: (value: string | null) => void;
  searchText: string;
  onSearchChange: (value: string) => void;
  onAdd: () => void;
  onRefresh: () => void;
  refreshing: boolean;
  selectedCount: number;
  onDeleteSelected: () => void;
  onExport: () => void;
  shownCount: number;
  totalCount: number;
}

/** Фильтры, кнопки и счётчик строк БСМ. */
export const TenderBsmToolbar: FC<ITenderBsmToolbarProps> = ({
  categoryOptions,
  categoryFilter,
  onCategoryChange,
  expenseOptions,
  expenseFilter,
  onExpenseChange,
  searchText,
  onSearchChange,
  onAdd,
  onRefresh,
  refreshing,
  selectedCount,
  onDeleteSelected,
  onExport,
  shownCount,
  totalCount,
}) => (
  <div className={styles.toolbar}>
    <div className={styles.filters}>
      <Select
        className={styles.categorySelect}
        classNames={{ popup: { root: styles.filterPopup } }}
        popupMatchSelectWidth={false}
        virtual={false}
        placeholder="Категория затрат"
        value={categoryFilter}
        onChange={(value) => onCategoryChange(value ?? null)}
        allowClear
        showSearch
        optionFilterProp="label"
        options={categoryOptions}
      />
      <Select
        className={styles.expenseSelect}
        classNames={{ popup: { root: styles.filterPopup } }}
        popupMatchSelectWidth={false}
        virtual={false}
        placeholder="Фильтр по затрате..."
        value={expenseFilter}
        onChange={(value) => onExpenseChange(value ?? null)}
        allowClear
        showSearch
        optionFilterProp="label"
        options={expenseOptions}
      />
      <Input
        className={styles.searchInput}
        placeholder="Поиск по наименованию..."
        prefix={<SearchOutlined />}
        value={searchText}
        onChange={(e) => onSearchChange(e.target.value)}
        allowClear
      />
    </div>
    <div className={styles.actions}>
      <Button type="primary" icon={<PlusOutlined />} onClick={onAdd}>
        Добавить строку
      </Button>
      <Popconfirm
        title="Обновить из расчёта?"
        description="Добавятся новые материалы расчёта, обновятся количество и число позиций. Правки, ручные и удалённые строки сохранятся."
        okText="Обновить"
        cancelText="Отмена"
        onConfirm={onRefresh}
      >
        <Button icon={<ReloadOutlined />} loading={refreshing}>
          Обновить из расчёта
        </Button>
      </Popconfirm>
      {selectedCount > 0 && (
        <Popconfirm
          title={`Удалить выбранные строки (${selectedCount})?`}
          okText="Удалить"
          cancelText="Отмена"
          okButtonProps={{ danger: true }}
          onConfirm={onDeleteSelected}
        >
          <Button danger icon={<DeleteOutlined />}>
            Удалить выбранные ({selectedCount})
          </Button>
        </Popconfirm>
      )}
      <Tooltip title="Выгружаются все строки БСМ, без учёта фильтров">
        <Button icon={<FileExcelOutlined />} onClick={onExport}>
          Экспорт в Excel
        </Button>
      </Tooltip>
      <span className={styles.counter}>
        Строк: {shownCount} из {totalCount}
      </span>
    </div>
  </div>
);
