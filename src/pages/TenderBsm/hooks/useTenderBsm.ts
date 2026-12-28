import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { message } from 'antd';
import { fetchTenders as apiFetchTenders } from '../../../lib/api/tenders';
import { listDetailCostCategoriesWithCategory } from '../../../lib/api/costs';
import { listUnits } from '../../../lib/api/nomenclatures';
import {
  createTenderBsmItem,
  deleteTenderBsmItems,
  fetchTenderBsm,
  importTenderBsm,
  refreshTenderBsm,
  updateTenderBsmItem,
} from '../../../lib/api/tenderBsm';
import type {
  ITenderBsmCreatePayload,
  ITenderBsmImportPayload,
  ITenderBsmItem,
  ITenderBsmRefreshScope,
  ITenderBsmUpdatePayload,
} from '../../../lib/api/tenderBsm';
import type { Tender, TenderOption } from '../../Bsm/types';
import { insertBsmItem } from '../tenderBsmHelpers';

export interface ICostOption {
  value: string;
  label: string;
}

/** Категория затрат из справочника. */
export interface ICostCategoryOption {
  value: string;
  label: string;
}

/** Детализация затрат; label — «детализация / локализация», fullLabel — с категорией. */
export interface ICostDetailOption {
  value: string;
  categoryId: string;
  categoryName: string;
  name: string;
  location: string | null;
  label: string;
  fullLabel: string;
}

export interface ICostRefs {
  categories: ICostCategoryOption[];
  details: ICostDetailOption[];
}

const errorText = (error: unknown): string =>
  error instanceof Error && error.message ? error.message : 'Неизвестная ошибка';

/** Вспомогательные материалы в БСМ не входят: бэкенд их уже отсекает, это страховка. */
const withoutAuxiliary = (rows: ITenderBsmItem[]): ITenderBsmItem[] =>
  rows.filter((row) => row.material_type !== 'вспомогат.');

const versionOf = (tender: Tender): number => tender.version || 1;

/** Данные и действия страницы «БСМ» (/tender-bsm). */
export const useTenderBsm = () => {
  const [tenders, setTenders] = useState<Tender[]>([]);
  const [selectedTenderId, setSelectedTenderId] = useState<string | null>(null);
  const [selectedTenderTitle, setSelectedTenderTitle] = useState<string | null>(null);
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null);
  const [items, setItems] = useState<ITenderBsmItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [importing, setImporting] = useState(false);
  const [categoryFilter, setCategoryFilter] = useState<string | null>(null);
  const [expenseFilter, setExpenseFilter] = useState<string | null>(null);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [units, setUnits] = useState<string[]>([]);
  const [costOptions, setCostOptions] = useState<ICostOption[]>([]);
  const [costRefs, setCostRefs] = useState<ICostRefs>({ categories: [], details: [] });

  // Идентификатор текущего тендера и номер последнего запроса: ответы, пришедшие после смены тендера, игнорируем.
  const tenderIdRef = useRef<string | null>(null);
  const requestIdRef = useRef(0);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const data = await apiFetchTenders();
        if (cancelled) return;
        setTenders(
          data.map((t) => ({
            id: t.id,
            title: t.title,
            tender_number: t.tender_number,
            client_name: t.client_name,
            version: t.version ?? undefined,
            is_archived: t.is_archived ?? undefined,
          })),
        );
      } catch (error) {
        console.error('Error fetching tenders:', error);
        message.error(`Ошибка загрузки тендеров: ${errorText(error)}`);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // Справочники формы (затраты, единицы) — один раз.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [categories, unitRows] = await Promise.all([
          listDetailCostCategoriesWithCategory(),
          listUnits(),
        ]);
        if (cancelled) return;
        const details = categories.map((cat) => {
          const categoryName = cat.cost_categories?.name ?? '';
          const location = (cat as { location?: string | null }).location ?? null;
          const own = [cat.name, location].filter(Boolean).join(' / ');
          return {
            value: cat.id,
            categoryId: cat.cost_category_id,
            categoryName,
            name: cat.name,
            location,
            label: own,
            fullLabel: [categoryName, own].filter(Boolean).join(' / '),
          };
        });
        setCostOptions(details.map(({ value, fullLabel }) => ({ value, label: fullLabel })));
        const uniqueCategories = new Map<string, string>();
        details.forEach((d) => {
          if (d.categoryName && !uniqueCategories.has(d.categoryId)) uniqueCategories.set(d.categoryId, d.categoryName);
        });
        setCostRefs({
          categories: Array.from(uniqueCategories, ([value, label]) => ({ value, label })),
          details,
        });
        setUnits(
          unitRows
            .filter((u) => u.is_active !== false)
            .map((u) => u.code)
            .filter(Boolean)
            .sort((a, b) => a.localeCompare(b, 'ru')),
        );
      } catch (error) {
        console.error('Error fetching BSM references:', error);
        message.error(`Не удалось загрузить справочники затрат и единиц: ${errorText(error)}`);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // Строки тендера — единственное место загрузки: первый GET засевает строки на сервере.
  useEffect(() => {
    tenderIdRef.current = selectedTenderId;
    const requestId = ++requestIdRef.current;
    setSelectedIds([]);
    setCategoryFilter(null);
    setExpenseFilter(null);
    if (!selectedTenderId) {
      setItems([]);
      setLoading(false);
      return;
    }
    setItems([]);
    setLoading(true);
    (async () => {
      try {
        const data = await fetchTenderBsm(selectedTenderId);
        if (requestId !== requestIdRef.current) return;
        setItems(withoutAuxiliary(data));
      } catch (error) {
        if (requestId !== requestIdRef.current) return;
        console.error('Error fetching tender BSM:', error);
        message.error(`Ошибка загрузки БСМ: ${errorText(error)}`);
      } finally {
        if (requestId === requestIdRef.current) setLoading(false);
      }
    })();
  }, [selectedTenderId]);

  const tenderTitleOptions = useMemo<TenderOption[]>(() => {
    const unique = new Map<string, TenderOption>();
    tenders.forEach((t) => {
      if (!unique.has(t.title)) {
        unique.set(t.title, { value: t.title, label: t.title, clientName: t.client_name });
      }
    });
    return Array.from(unique.values());
  }, [tenders]);

  const versionsByTitle = useMemo(() => {
    const map = new Map<string, { value: number; label: string }[]>();
    tenders.forEach((t) => {
      const list = map.get(t.title) ?? [];
      list.push({ value: versionOf(t), label: `Версия ${versionOf(t)}` });
      map.set(t.title, list);
    });
    map.forEach((list) => list.sort((a, b) => b.value - a.value));
    return map;
  }, [tenders]);

  const getTenderTitles = useCallback((): TenderOption[] => tenderTitleOptions, [tenderTitleOptions]);
  const getVersionsForTitle = useCallback(
    (title: string): { value: number; label: string }[] => versionsByTitle.get(title) ?? [],
    [versionsByTitle],
  );

  const selectedTender = useMemo(
    () => tenders.find((t) => t.id === selectedTenderId) ?? null,
    [tenders, selectedTenderId],
  );

  const selectTender = useCallback((tender: Tender) => {
    setSelectedTenderTitle(tender.title);
    setSelectedVersion(versionOf(tender));
    setSelectedTenderId(tender.id);
  }, []);

  // Смена названия: берём последнюю версию. Очистка поля (undefined/пусто) — возврат к экрану выбора.
  const handleTenderTitleChange = useCallback(
    (title?: string) => {
      if (!title) {
        setSelectedTenderTitle(null);
        setSelectedVersion(null);
        setSelectedTenderId(null);
        return;
      }
      const latest = tenders
        .filter((t) => t.title === title)
        .sort((a, b) => versionOf(b) - versionOf(a))[0];
      setSelectedTenderTitle(title);
      if (latest) {
        setSelectedVersion(versionOf(latest));
        setSelectedTenderId(latest.id);
      } else {
        setSelectedVersion(null);
        setSelectedTenderId(null);
      }
    },
    [tenders],
  );

  const handleVersionChange = useCallback(
    (version: number) => {
      setSelectedVersion(version);
      const tender = tenders.find((t) => t.title === selectedTenderTitle && versionOf(t) === version);
      if (tender) setSelectedTenderId(tender.id);
    },
    [tenders, selectedTenderTitle],
  );

  const updateItem = useCallback(
    async (id: string, patch: ITenderBsmUpdatePayload): Promise<boolean> => {
      const tenderId = tenderIdRef.current;
      if (!tenderId) return false;
      try {
        const updated = await updateTenderBsmItem(tenderId, id, patch);
        if (tenderIdRef.current === tenderId) {
          // Ответ сервера заменяет строку целиком; при смене затраты она переезжает на новое место.
          setItems((prev) => {
            const previous = prev.find((item) => item.id === id);
            if (previous && previous.detail_cost_category_id !== updated.detail_cost_category_id) {
              return insertBsmItem(prev.filter((item) => item.id !== id), updated);
            }
            return prev.map((item) => (item.id === id ? updated : item));
          });
        }
        return true;
      } catch (error) {
        message.error(`Не удалось сохранить: ${errorText(error)}`);
        return false;
      }
    },
    [],
  );

  const createItem = useCallback(async (payload: ITenderBsmCreatePayload): Promise<boolean> => {
    const tenderId = tenderIdRef.current;
    if (!tenderId) return false;
    try {
      const created = await createTenderBsmItem(tenderId, payload);
      if (tenderIdRef.current === tenderId) {
        setItems((prev) => insertBsmItem(prev, created));
      }
      return true;
    } catch (error) {
      message.error(`Не удалось добавить строку: ${errorText(error)}`);
      return false;
    }
  }, []);

  const deleteItems = useCallback(async (ids: string[]): Promise<boolean> => {
    const tenderId = tenderIdRef.current;
    if (!tenderId || ids.length === 0) return false;
    try {
      await deleteTenderBsmItems(tenderId, ids);
      if (tenderIdRef.current === tenderId) {
        const removed = new Set(ids);
        setItems((prev) => prev.filter((item) => !removed.has(item.id)));
        setSelectedIds((prev) => prev.filter((id) => !removed.has(id)));
      }
      return true;
    } catch (error) {
      message.error(`Не удалось удалить: ${errorText(error)}`);
      return false;
    }
  }, []);

  const refresh = useCallback(async (scope: ITenderBsmRefreshScope): Promise<boolean> => {
    const tenderId = tenderIdRef.current;
    if (!tenderId) return false;
    setRefreshing(true);
    try {
      const result = await refreshTenderBsm(tenderId, scope);
      if (tenderIdRef.current !== tenderId) return false;
      const rows = withoutAuxiliary(result.items);
      setItems(rows);
      const present = new Set(rows.map((item) => item.id));
      setSelectedIds((prev) => prev.filter((id) => present.has(id)));
      message.success(
        `Добавлено ${result.added}, обновлено ${result.updated}, выпало из расчёта ${result.obsolete}` +
          (result.duplicates > 0 ? `, пропущено дублей ${result.duplicates}` : '') +
          (result.links_filled && result.links_filled > 0 ? `, ссылок на КП подтянуто ${result.links_filled}` : ''),
      );
      return true;
    } catch (error) {
      message.error(`Не удалось обновить из расчёта: ${errorText(error)}`);
      return false;
    } finally {
      setRefreshing(false);
    }
  }, []);

  const importRows = useCallback(async (payload: ITenderBsmImportPayload, fileSkipped: number): Promise<boolean> => {
    const tenderId = tenderIdRef.current;
    if (!tenderId) return false;
    setImporting(true);
    try {
      const result = await importTenderBsm(tenderId, payload);
      if (tenderIdRef.current !== tenderId) return false;
      const rows = withoutAuxiliary(result.items);
      setItems(rows);
      const present = new Set(rows.map((item) => item.id));
      setSelectedIds((prev) => prev.filter((id) => present.has(id)));
      message.success(
        `Импорт: обновлено ${result.updated}, добавлено ${result.added}, без изменений ${result.unchanged}, ` +
          `пропущено ${result.skipped + fileSkipped}, повторов ${result.duplicates}`,
      );
      return true;
    } catch (error) {
      message.error(`Не удалось импортировать: ${errorText(error)}`);
      return false;
    } finally {
      setImporting(false);
    }
  }, []);

  return {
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
  };
};
