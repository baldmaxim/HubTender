import { useCallback, useDeferredValue, useLayoutEffect, useMemo, useState } from 'react';
import type { CSSProperties, FC } from 'react';
import { Button, Card, Empty, Select, Table, Typography, message, theme } from 'antd';
import { ReloadOutlined, UploadOutlined } from '@ant-design/icons';
import { useIsMobile } from '../../hooks/useIsMobile';
import { useTableScrollY } from '../Analytics/ObjectComparison/hooks/useTableScrollY';
import { createTenderBsmKpLinks } from '../../lib/api/tenderBsm';
import type { ITenderBsmItem } from '../../lib/api/tenderBsm';
import { useTenderBsm } from './hooks/useTenderBsm';
import { useTenderKpOptions } from './hooks/useTenderKpOptions';
import { TenderBsmSelectionScreen } from './components/TenderBsmSelectionScreen';
import { TenderBsmToolbar } from './components/TenderBsmToolbar';
import type { IExpenseOption } from './components/TenderBsmToolbar';
import { TenderBsmItemModal } from './components/TenderBsmItemModal';
import { TenderBsmRefreshModal } from './components/TenderBsmRefreshModal';
import { TenderBsmImportModal } from './components/TenderBsmImportModal';
import { TenderBsmCardList } from './components/TenderBsmCardList';
import {
  buildTenderBsmColumns,
  TENDER_BSM_SELECTION_WIDTH,
  TENDER_BSM_TABLE_WIDTH,
} from './components/tenderBsmColumns';
import { exportTenderBsmToExcel } from './utils/tenderBsmExport';
import { EXPENSE_NONE, getItemCostLabel, isPortalKpLink } from './tenderBsmHelpers';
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
    importing,
    categoryFilter,
    setCategoryFilter,
    expenseFilter,
    setExpenseFilter,
    selectedIds,
    setSelectedIds,
    units,
    costOptions,
    costRefs,
    updateItem,
    createItem,
    deleteItems,
    refresh,
    importRows,
  } = useTenderBsm();

  const [searchText, setSearchText] = useState('');
  // Отложенный поиск: срочный рендер кейстрока идёт со старым списком, перефильтрация — в deferred-проходе.
  const deferredSearch = useDeferredValue(searchText);
  const [modal, setModal] = useState<IModalState>({ open: false, item: null });
  const [refreshOpen, setRefreshOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const { options: kpOptions, loading: kpLoading } = useTenderKpOptions(selectedTender?.tender_number?.trim() || null);

  // Категории: порядок по минимальному category_order, '—' (без категории) в конце.
  const categoryOptions = useMemo<IExpenseOption[]>(() => {
    const byValue = new Map<string, { label: string; order: number | null }>();
    items.forEach((item) => {
      const value = item.cost_category_name ?? EXPENSE_NONE;
      const known = byValue.get(value);
      if (!known) {
        byValue.set(value, { label: item.cost_category_name ?? '—', order: item.category_order });
      } else if (item.category_order !== null && (known.order === null || item.category_order < known.order)) {
        known.order = item.category_order;
      }
    });
    return Array.from(byValue, ([value, { label, order }]) => ({ value, label, order }))
      .sort((a, b) => {
        if (a.value === EXPENSE_NONE || b.value === EXPENSE_NONE) return a.value === EXPENSE_NONE ? 1 : -1;
        if (a.order !== b.order) {
          if (a.order === null) return 1;
          if (b.order === null) return -1;
          return a.order - b.order;
        }
        return a.label.localeCompare(b.label, 'ru');
      })
      .map(({ value, label }) => ({ value, label }));
  }, [items]);

  // Фильтр затраты: порядок как у сервера (category_order), '—' в конце. Выбрана категория — только её затраты, без префикса.
  const expenseOptions = useMemo<IExpenseOption[]>(() => {
    const byValue = new Map<string, { label: string; order: number | null }>();
    items.forEach((item) => {
      if (categoryFilter && (item.cost_category_name ?? EXPENSE_NONE) !== categoryFilter) return;
      const value = item.detail_cost_category_id ?? EXPENSE_NONE;
      if (!byValue.has(value)) {
        byValue.set(value, { label: getItemCostLabel(item, !categoryFilter), order: item.category_order });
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
  }, [items, categoryFilter]);

  // Строк с выбранной категорией/затратой не осталось (сменили затрату, удалили) — фильтр сбрасываем.
  // useLayoutEffect — чтобы поле фильтра не успело показать UUID.
  useLayoutEffect(() => {
    if (categoryFilter && !categoryOptions.some((o) => o.value === categoryFilter)) setCategoryFilter(null);
    if (expenseFilter && !expenseOptions.some((o) => o.value === expenseFilter)) setExpenseFilter(null);
  }, [categoryFilter, expenseFilter, categoryOptions, expenseOptions, setCategoryFilter, setExpenseFilter]);

  // Смена категории сбрасывает затрату, если она не из новой категории.
  const handleCategoryChange = useCallback(
    (value: string | null) => {
      setCategoryFilter(value);
      if (!value || !expenseFilter) return;
      const belongs = items.some(
        (item) =>
          (item.cost_category_name ?? EXPENSE_NONE) === value &&
          (item.detail_cost_category_id ?? EXPENSE_NONE) === expenseFilter,
      );
      if (!belongs) setExpenseFilter(null);
    },
    [items, expenseFilter, setCategoryFilter, setExpenseFilter],
  );

  const filteredItems = useMemo(() => {
    let result = items;
    if (categoryFilter) {
      result = result.filter((item) => (item.cost_category_name ?? EXPENSE_NONE) === categoryFilter);
    }
    if (expenseFilter) {
      result = result.filter((item) => (item.detail_cost_category_id ?? EXPENSE_NONE) === expenseFilter);
    }
    const query = deferredSearch.trim().toLowerCase();
    if (query) {
      result = result.filter((item) => item.name.toLowerCase().includes(query));
    }
    return result;
  }, [items, categoryFilter, expenseFilter, deferredSearch]);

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
    () => buildTenderBsmColumns({ onUpdate: updateItem, onDelete: handleDeleteOne, costOptions, kpOptions, kpLoading }),
    [updateItem, handleDeleteOne, costOptions, kpOptions, kpLoading],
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

  const handleExport = async () => {
    if (exporting || !selectedTenderId) return;
    const meta = {
      tenderTitle: selectedTenderTitle ?? '',
      tenderNumber: selectedTender?.tender_number ?? '',
      version: selectedVersion,
    };
    const kpIds = new Set(items.flatMap((item) => (item.kp_file_id ? [item.kp_file_id] : [])));
    if (kpIds.size === 0 && !items.some((item) => isPortalKpLink(item.quote_link))) {
      if (!exportTenderBsmToExcel(items, meta)) message.info('Нет строк для выгрузки');
      return;
    }
    setExporting(true);
    try {
      // Ссылки портала создаются при каждой выгрузке; при ошибке файл со старыми ссылками не отдаём.
      const { links, quote_links: quoteLinks } = await createTenderBsmKpLinks(selectedTenderId);
      const kpUrls = new Map(links.map((link) => [link.kp_file_id, link.url]));
      if ([...kpIds].some((id) => !kpUrls.has(id))) {
        message.error('Не удалось создать ссылки на КП портала: выгрузка отменена');
        return;
      }
      // Нераспознанные сервером ссылки из колонки остаются как есть.
      const quoteUrls = new Map(
        quoteLinks.flatMap(({ quote_link, kp_file_id }): [string, string][] => {
          const url = kpUrls.get(kp_file_id);
          return url ? [[quote_link.trim(), url]] : [];
        }),
      );
      const kpExpiresAt =
        links.map((link) => link.expires_at).sort((a, b) => Date.parse(a) - Date.parse(b))[0] ?? null;
      exportTenderBsmToExcel(items, { ...meta, kpUrls, quoteUrls, kpExpiresAt });
    } catch (error) {
      const reason = error instanceof Error ? error.message : 'ошибка запроса';
      // Выгрузку отменяем всегда: иначе Заказчику уйдут бессрочные внутренние ссылки.
      message.error(`Не удалось создать ссылки на КП портала, выгрузка отменена: ${reason}`);
    } finally {
      setExporting(false);
    }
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
        <Empty
          description="БСМ пуста. Выберите затрату и нажмите «Обновить из расчёта» или импортируйте Excel."
          className={styles.empty}
        >
          <div className={styles.emptyActions}>
            <Button type="primary" icon={<ReloadOutlined />} onClick={() => setRefreshOpen(true)}>
              Обновить из расчёта
            </Button>
            <Button icon={<UploadOutlined />} onClick={() => setImportOpen(true)}>
              Импорт из Excel
            </Button>
          </div>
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
        categoryOptions={categoryOptions}
        categoryFilter={categoryFilter}
        onCategoryChange={handleCategoryChange}
        expenseOptions={expenseOptions}
        expenseFilter={expenseFilter}
        onExpenseChange={setExpenseFilter}
        searchText={searchText}
        onSearchChange={setSearchText}
        onAdd={openCreate}
        onRefresh={() => setRefreshOpen(true)}
        onImport={() => setImportOpen(true)}
        selectedCount={visibleSelectedIds.length}
        onDeleteSelected={() => void handleDeleteSelected()}
        onExport={() => void handleExport()}
        exportLoading={exporting}
        shownCount={filteredItems.length}
        totalCount={items.length}
      />
      {renderBody()}
      <TenderBsmRefreshModal
        open={refreshOpen}
        costRefs={costRefs}
        defaultDetailId={defaultCostId}
        defaultCategoryName={categoryFilter && categoryFilter !== EXPENSE_NONE ? categoryFilter : null}
        confirmLoading={refreshing}
        onCancel={() => setRefreshOpen(false)}
        onSubmit={refresh}
      />
      <TenderBsmImportModal
        open={importOpen}
        costRefs={costRefs}
        defaultDetailId={defaultCostId}
        confirmLoading={importing}
        onCancel={() => setImportOpen(false)}
        onSubmit={importRows}
      />
      <TenderBsmItemModal
        open={modal.open}
        item={modal.item}
        units={units}
        costOptions={costOptions}
        kpOptions={kpOptions}
        kpLoading={kpLoading}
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
