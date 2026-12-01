import { useCallback, useDeferredValue, useMemo, useState } from 'react';
import type { CSSProperties, FC } from 'react';
import { Button, Card, Empty, Select, Table, Typography, message, theme } from 'antd';
import { PlusOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../hooks/useIsMobile';
import { useTableScrollY } from '../Analytics/ObjectComparison/hooks/useTableScrollY';
import type { ITenderBsmItem } from '../../lib/api/tenderBsm';
import { useTenderBsm } from './hooks/useTenderBsm';
import { TenderBsmSelectionScreen } from './components/TenderBsmSelectionScreen';
import { TenderBsmToolbar } from './components/TenderBsmToolbar';
import type { IExpenseOption } from './components/TenderBsmToolbar';
import { TenderBsmItemModal } from './components/TenderBsmItemModal';
import { TenderBsmCardList } from './components/TenderBsmCardList';
import {
  buildTenderBsmColumns,
  TENDER_BSM_SELECTION_WIDTH,
  TENDER_BSM_TABLE_WIDTH,
} from './components/tenderBsmColumns';
import { exportTenderBsmToExcel } from './utils/tenderBsmExport';
import { EXPENSE_NONE, getItemCostLabel } from './tenderBsmHelpers';
import styles from './TenderBsm.module.css';

const { Text, Title } = Typography;

interface IModalState {
  open: boolean;
  /** Строка для правки; null — добавление. Сохраняется при закрытии, чтобы заголовок не мигал. */
  item: ITenderBsmItem | null;
}

/** Страница «БСМ» (/tender-bsm): базовая стоимость материалов по тендеру. */
const TenderBsm: FC = () => {
  const { isPhone, isPhoneDevice } = useIsMobile();
  const { token } = theme.useToken();
  const {
    tenders,
    selectedTender,
    selectedTenderId,
    selectedTenderTitle,
    selectedVersion,
    getTenderTitles,
    getVersionsForTitle,
    selectTender,
    handleTenderTitleChange,
    handleVersionChange,
    items,
    loading,
    refreshing,
    expenseFilter,
    setExpenseFilter,
    selectedIds,
    setSelectedIds,
    units,
    costOptions,
    updateItem,
    createItem,
    deleteItems,
    refresh,
  } = useTenderBsm();

  const [searchText, setSearchText] = useState('');
  // Отложенный поиск: срочный рендер кейстрока идёт со старым списком, перефильтрация — в deferred-проходе.
  const deferredSearch = useDeferredValue(searchText);
  const [modal, setModal] = useState<IModalState>({ open: false, item: null });

  // Фильтр затраты: порядок как у сервера (category_order), '—' в конце.
  const expenseOptions = useMemo<IExpenseOption[]>(() => {
    const byValue = new Map<string, { label: string; order: number | null }>();
    items.forEach((item) => {
      const value = item.detail_cost_category_id ?? EXPENSE_NONE;
      if (!byValue.has(value)) {
        byValue.set(value, { label: getItemCostLabel(item), order: item.category_order });
      }
    });
    return Array.from(byValue, ([value, { label, order }]) => ({ value, label, order }))
      .sort((a, b) => {
        if (a.label === '—' || b.label === '—') return a.label === '—' ? 1 : -1;
        if (a.order !== b.order) {
          if (a.order === null) return 1;
          if (b.order === null) return -1;
          return a.order - b.order;
        }
        return a.label.localeCompare(b.label, 'ru');
      })
      .map(({ value, label }) => ({ value, label }));
  }, [items]);

  const filteredItems = useMemo(() => {
    let result = items;
    if (expenseFilter) {
      result = result.filter((item) => (item.detail_cost_category_id ?? EXPENSE_NONE) === expenseFilter);
    }
    const query = deferredSearch.trim().toLowerCase();
    if (query) {
      result = result.filter((item) => item.name.toLowerCase().includes(query));
    }
    return result;
  }, [items, expenseFilter, deferredSearch]);

  // Выделение считаем только по видимым строкам: скрытые фильтром не должны удаляться «молча».
  const visibleSelectedIds = useMemo(() => {
    const visible = new Set(filteredItems.map((item) => item.id));
    return selectedIds.filter((id) => visible.has(id));
  }, [selectedIds, filteredItems]);

  const { ref: tableWrapRef, scrollY: tableScrollY } = useTableScrollY(
    !!selectedTenderId && !isPhoneDevice,
    `${selectedTenderId}|${loading}|${items.length > 0}|${filteredItems.length > 0}|${visibleSelectedIds.length > 0}`,
  );

  const handleDeleteOne = useCallback((id: string) => deleteItems([id]), [deleteItems]);
  const columns = useMemo(
    () => buildTenderBsmColumns({ onUpdate: updateItem, onDelete: handleDeleteOne }),
    [updateItem, handleDeleteOne],
  );

  const openCreate = () => setModal({ open: true, item: null });
  const openEdit = useCallback((item: ITenderBsmItem) => setModal({ open: true, item }), []);
  const closeModal = () => setModal((prev) => ({ ...prev, open: false }));

  // Затрата по умолчанию для новой строки — активный фильтр, если это реальная затрата.
  const defaultCostId = expenseFilter && expenseFilter !== EXPENSE_NONE ? expenseFilter : undefined;

  const handleDeleteSelected = async () => {
    if (await deleteItems(visibleSelectedIds)) {
      message.success(`Удалено строк: ${visibleSelectedIds.length}`);
    }
  };

  const handleExport = () => {
    const ok = exportTenderBsmToExcel(items, {
      tenderTitle: selectedTenderTitle ?? '',
      tenderNumber: selectedTender?.tender_number ?? '',
      version: selectedVersion,
    });
    if (!ok) message.info('Нет строк для выгрузки');
  };

  if (!selectedTenderId) {
    return (
      <TenderBsmSelectionScreen
        tenders={tenders}
        selectedTenderTitle={selectedTenderTitle}
        selectedVersion={selectedVersion}
        getTenderTitles={getTenderTitles}
        getVersionsForTitle={getVersionsForTitle}
        onTenderTitleChange={handleTenderTitleChange}
        onVersionChange={handleVersionChange}
        onTenderSelect={selectTender}
      />
    );
  }

  const cssVars = {
    '--tb-muted': token.colorTextSecondary,
    '--tb-text': token.colorText,
    '--tb-border': token.colorBorderSecondary,
    '--tb-bg': token.colorBgContainer,
    '--tb-fill': token.colorFillQuaternary,
    '--tb-accent': token.colorPrimary,
    '--tb-radius': `${token.borderRadiusLG}px`,
  } as CSSProperties;

  const header = (
    <div className={styles.head}>
      {!isPhone && (
        <Title level={4} className={styles.title}>
          БСМ — базовая стоимость материалов
        </Title>
      )}
      <div className={styles.headSelects}>
        <div className={styles.headField}>
          {!isPhone && <Text type="secondary">Тендер:</Text>}
          <Select
            className={`tender-select ${styles.tenderSelect}`}
            placeholder="Выберите тендер"
            value={selectedTenderTitle}
            onChange={handleTenderTitleChange}
            showSearch
            optionFilterProp="label"
            filterOption={(input, option) => (option?.label ?? '').toLowerCase().includes(input.toLowerCase())}
            options={getTenderTitles()}
            allowClear
          />
        </div>
        <div className={styles.headField}>
          {!isPhone && <Text type="secondary">Версия:</Text>}
          <Select
            className={styles.versionSelect}
            placeholder="Версия"
            value={selectedVersion}
            onChange={handleVersionChange}
            disabled={!selectedTenderTitle}
            options={selectedTenderTitle ? getVersionsForTitle(selectedTenderTitle) : []}
          />
        </div>
      </div>
    </div>
  );

  const showEmpty = !loading && items.length === 0;

  const renderBody = () => {
    if (showEmpty) {
      return (
        <Empty description="Материалов нет" className={styles.empty}>
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            Добавить строку
          </Button>
        </Empty>
      );
    }
    if (isPhoneDevice) {
      return <TenderBsmCardList items={filteredItems} loading={loading} onSelect={openEdit} />;
    }
    return (
      <div ref={tableWrapRef}>
        <Table<ITenderBsmItem>
          bordered
          size="small"
          rowKey="id"
          dataSource={filteredItems}
          columns={columns}
          loading={loading}
          pagination={false}
          // Виртуализация: на тысячах строк с полями ввода без неё любая перерисовка тяжёлая.
          virtual
          scroll={{ x: TENDER_BSM_TABLE_WIDTH, y: tableScrollY }}
          rowSelection={{
            columnWidth: TENDER_BSM_SELECTION_WIDTH,
            selectedRowKeys: visibleSelectedIds,
            onChange: (keys) => setSelectedIds(keys.map(String)),
          }}
          locale={{ emptyText: 'Нет строк по фильтру' }}
        />
      </div>
    );
  };

  return (
    <Card bordered={false} className={styles.page} style={cssVars} title={header}>
      <TenderBsmToolbar
        expenseOptions={expenseOptions}
        expenseFilter={expenseFilter}
        onExpenseChange={setExpenseFilter}
        searchText={searchText}
        onSearchChange={setSearchText}
        onAdd={openCreate}
        onRefresh={() => void refresh()}
        refreshing={refreshing}
        selectedCount={visibleSelectedIds.length}
        onDeleteSelected={() => void handleDeleteSelected()}
        onExport={handleExport}
        shownCount={filteredItems.length}
        totalCount={items.length}
      />
      {renderBody()}
      <TenderBsmItemModal
        open={modal.open}
        item={modal.item}
        units={units}
        costOptions={costOptions}
        defaultCostId={defaultCostId}
        onCancel={closeModal}
        onCreate={createItem}
        onUpdate={updateItem}
        onDelete={isPhoneDevice ? handleDeleteOne : undefined}
      />
    </Card>
  );
};

export default TenderBsm;
