import { useState, useEffect, useCallback, useMemo } from 'react';
import { message } from 'antd';
import {
  type Tender,
  type TenderRegistryWithRelations,
  type HousingClassType,
  type ConstructionScopeType,
} from '../../../../lib/types';
import { useRealtimeTopic } from '../../../../lib/realtime/useRealtimeTopic';
import { useRealtimeAwareLoading } from '../../../../lib/realtime/useRealtimeAwareLoading';
import { fetchTenders as apiFetchTenders } from '../../../../lib/api/tenders';
import { fetchTenderRegistryWithRelations } from '../../../../lib/api/tenderRegistry';
import type { KanbanColumnKey } from '../../../Tenders/utils/tenderKanban';
import { buildRegistryStatusByTenderId } from '../utils/registryStatus';
import dayjs from 'dayjs';

export interface TenderRecord {
  key: string;
  id: string;
  tender: string;
  tenderNumber: string;
  deadline: string;
  daysUntilDeadline: number;
  client: string;
  estimatedCost: number;
  areaClient: number;
  areaSp: number;
  areaZakazchik: number;
  usdRate: number;
  eurRate: number;
  cnyRate: number;
  hasLinks: boolean;
  uploadFolder?: string;
  bsmLink?: string;
  tzLink?: string;
  qaFormLink?: string;
  projectFolderLink?: string;
  createdAt: string;
  description: string;
  /** Статус из «Перечня тендеров» (колонка канбана); null — статуса нет. */
  registryStatus: KanbanColumnKey | null;
  version: string;
  housingClass?: HousingClassType;
  constructionScope?: ConstructionScopeType;
  is_archived?: boolean;
  /** Исходные данные тендера из БД — используется в модальных окнах */
  raw: Tender;
  /** Дочерние версии для иерархического отображения в Ant Table */
  children?: TenderRecord[];
}

const formatTender = (tender: Tender, registryStatus: KanbanColumnKey | null): TenderRecord => ({
  ...tender,
  key: tender.id,
  id: tender.id,
  tender: tender.title,
  tenderNumber: tender.tender_number,
  deadline: tender.submission_deadline ? dayjs(tender.submission_deadline).format('DD.MM.YYYY') : '',
  daysUntilDeadline: tender.submission_deadline
    ? dayjs(tender.submission_deadline).diff(dayjs(), 'day')
    : 0,
  client: tender.client_name,
  estimatedCost: tender.cached_grand_total || 0,
  areaClient: tender.area_client || 0,
  areaSp: tender.area_sp || 0,
  areaZakazchik: tender.area_client || 0,
  usdRate: tender.usd_rate || 0,
  eurRate: tender.eur_rate || 0,
  cnyRate: tender.cny_rate || 0,
  hasLinks: !!(
    tender.upload_folder ||
    tender.bsm_link ||
    tender.tz_link ||
    tender.qa_form_link ||
    tender.project_folder_link
  ),
  uploadFolder: tender.upload_folder || undefined,
  bsmLink: tender.bsm_link || undefined,
  tzLink: tender.tz_link || undefined,
  qaFormLink: tender.qa_form_link || undefined,
  projectFolderLink: tender.project_folder_link || undefined,
  createdAt: dayjs(tender.created_at).format('DD.MM.YYYY'),
  description: tender.description || '',
  registryStatus,
  version: tender.version?.toString() || '1',
  housingClass: tender.housing_class || undefined,
  constructionScope: tender.construction_scope || undefined,
  raw: tender,
});

export const useTendersData = () => {
  const [tenders, setTenders] = useState<Tender[]>([]);
  const [registryRows, setRegistryRows] = useState<TenderRegistryWithRelations[]>([]);
  const [loading, setLoading] = useRealtimeAwareLoading(false);

  const loadTenders = useCallback(async () => {
    setLoading(true);
    try {
      // cached_grand_total уже посчитан триггером — тянем список одним запросом.
      // Через apiFetchTenders: при VITE_API_TENDERS_ENABLED=true идёт в Go BFF,
      // иначе — supabase direct (нулевая регрессия).
      const data = await apiFetchTenders();
      setTenders(data);
    } catch (err) {
      console.error('Неожиданная ошибка:', err);
      message.error('Произошла неожиданная ошибка');
    } finally {
      setLoading(false);
    }
  }, [setLoading]);

  // Перечень тендеров нужен только для колонки статуса: при ошибке таблицу не трогаем,
  // прежние строки перечня остаются.
  const loadRegistry = useCallback(async () => {
    try {
      setRegistryRows(await fetchTenderRegistryWithRelations());
    } catch (err) {
      console.error('Не удалось загрузить перечень тендеров:', err);
    }
  }, []);

  // Перечень грузим без ожидания: действия, ждущие обновления списка, не держим на нём.
  const fetchTenders = useCallback(async () => {
    void loadRegistry();
    await loadTenders();
  }, [loadTenders, loadRegistry]);

  const tendersData = useMemo(() => {
    const statusById = buildRegistryStatusByTenderId(tenders, registryRows);
    return tenders.map((t) => formatTender(t, statusById.get(t.id) ?? null));
  }, [tenders, registryRows]);

  // Native WS hub (Go BFF) path. Unlike Supabase Realtime we don't get the full
  // row payload — we just refetch the list on any tenders event. The broker's
  // 200ms debounce collapses bulk mutations.
  // Native WS hub broadcasts to the global `tenders` topic on any row
  // change (изменения tender_registry бэкенд тоже шлёт в этот топик). Every event
  // (DELETE included) triggers a refetch (the broker debounces bulk mutations
  // 200 ms): on a hidden workspace tab only the last event is replayed, so an
  // in-place DELETE strip would lose earlier changes.
  useRealtimeTopic('tenders', () => {
    void fetchTenders();
  });

  useEffect(() => {
    void fetchTenders();
  }, [fetchTenders]);

  return {
    tendersData,
    loading,
    fetchTenders,
  };
};
