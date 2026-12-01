/**
 * Хук для загрузки и управления данными коммерции
 */

import { useState, useEffect, useMemo, useRef } from 'react';
import { message } from 'antd';
import type { Tender, BoqItem, CurrencyType } from '../../../lib/types';
import type { PositionWithCommercialCost, MarkupTactic } from '../types';
import { useRealtimeAwareLoading } from '../../../lib/realtime/useRealtimeAwareLoading';
import { totalAmountFX, dedupeCurrencies } from '../../../utils/boq/currencyGuard';
import {
  calculateBoqItemCost,
  loadMarkupParameters,
  loadPricingDistribution,
  loadSubcontractGrowthExclusions,
  resetTypeCoefficientsCache,
} from '../../../services/markupTacticService';
import { fetchTenders } from '../../../lib/api/tenders';
import { useRealtimeTopic } from '../../../lib/realtime/useRealtimeTopic';
import { listMarkupTactics, getMarkupTactic } from '../../../lib/api/markup';
import { getTenderById, listAllBoqItemsForTender } from '../../../lib/api/fi';
import { loadTenderInsurance } from '../../../lib/api/insurance';
import { fetchPositionsWithCosts } from '../../../lib/api/positions';
import { loadRedistributionResults } from '../../../lib/api/redistributions';
import {
  resolveRedistributionConsumptionState,
  type RedistributionConsumptionState,
} from '../../../lib/redistribution/consumptionState';
import {
  pickFinancialCalculationInput,
  type FinancialCalculationInput,
} from '../../../lib/financial/calculationState';
import { computeLeafPositionIds } from '../../../utils/positions/leafPositions';
// Этап 0.1.2.3b: Commerce НЕ импортирует клиентский redistribution pipeline
// (applyRedistributionPipeline / buildResultRows / computeInsuranceTotal /
// computeCumulativePositionDeltas / smartRounding) — все деньги приходят из
// server prepared response (backend/internal/calc).

type CommerceBoqItem = Pick<
  BoqItem,
  'id' |
  'tender_id' |
  'client_position_id' |
  'sort_number' |
  'boq_item_type' |
  'material_type' |
  'quantity' |
  'unit_rate' |
  'currency_type' |
  'delivery_price_type' |
  'delivery_amount' |
  'consumption_coefficient' |
  'parent_work_item_id' |
  'total_amount' |
  'detail_cost_category_id' |
  'total_commercial_material_cost' |
  'total_commercial_work_cost'
>;

type TenderRates = Pick<Tender, 'usd_rate' | 'eur_rate' | 'cny_rate'>;
type CalculationTactic = Parameters<typeof calculateBoqItemCost>[1];

type CommerceCalculationContext = {
  tenderRates: TenderRates;
  // 0-F2: состояние финансового расчёта из per-tender чтения. Список тендеров
  // грузится ОДИН раз на маунте, поэтому политика гейтов берётся отсюда —
  // этот запрос повторяется на каждом loadPositions.
  financial: FinancialCalculationInput | null;
  tactic: CalculationTactic | null;
  markupParameters: Map<string, number>;
  pricingDistribution: Awaited<ReturnType<typeof loadPricingDistribution>>;
  exclusions: Awaited<ReturnType<typeof loadSubcontractGrowthExclusions>>;
};

type AggregatedPositionLoadResult = {
  positions: PositionWithCommercialCost[];
  referenceTotal: number;
  boqItems: CommerceBoqItem[] | null;
  missingCurrencies: CurrencyType[];
};

type PositionAccumulator = {
  baseTotal: number;
  commercialTotal: number;
  materialCostTotal: number;
  workCostTotal: number;
  itemsCount: number;
};

function applyLeafFlags(positions: PositionWithCommercialCost[]): PositionWithCommercialCost[] {
  const leafIds = computeLeafPositionIds(positions);
  return positions.map((position) => ({
    ...position,
    is_leaf: leafIds.has(position.id),
  }));
}

function buildPositionsFromBoqItems(
  clientPositions: PositionWithCommercialCost[],
  boqItems: CommerceBoqItem[],
  context: CommerceCalculationContext
): AggregatedPositionLoadResult {
  const totalsByPosition = new Map<string, PositionAccumulator>();
  let referenceTotal = 0;

  resetTypeCoefficientsCache();

  // Перезаписываем total_commercial_*_cost в boqItems live-calc значениями,
  // чтобы общий redistributionPipeline (buildResultRows) видел те же per-item
  // числа, что и CR. Без этого для позиций без category-redistribution
  // (когда snapshot не содержит строки на boq_item) КП использовал бы
  // stored DB-значения, а CR — свежий live-calc, и итоги расходились.
  const enrichedBoqItems: CommerceBoqItem[] = [];
  const missing: CurrencyType[] = [];

  for (const item of boqItems) {
    // Fail-closed: нет курса → НЕ используем сохранённое как live-результат.
    const baseFX = totalAmountFX(item, context.tenderRates);
    if (baseFX.value === null) {
      missing.push(...baseFX.missingCurrencies);
      continue;
    }
    const itemBase = baseFX.value;
    const liveCommercialCosts = context.tactic
      ? calculateBoqItemCost(
          {
            ...item,
            total_amount: itemBase,
          },
          context.tactic,
          context.markupParameters,
          context.pricingDistribution,
          context.exclusions
        )
      : null;
    const itemMaterial = liveCommercialCosts?.materialCost ?? item.total_commercial_material_cost ?? 0;
    const itemWork = liveCommercialCosts?.workCost ?? item.total_commercial_work_cost ?? 0;

    enrichedBoqItems.push({
      ...item,
      total_commercial_material_cost: itemMaterial,
      total_commercial_work_cost: itemWork,
    });

    referenceTotal += itemBase;

    const currentTotals = totalsByPosition.get(item.client_position_id) || {
      baseTotal: 0,
      commercialTotal: 0,
      materialCostTotal: 0,
      workCostTotal: 0,
      itemsCount: 0,
    };

    currentTotals.baseTotal += itemBase;
    currentTotals.commercialTotal += itemMaterial + itemWork;
    currentTotals.materialCostTotal += itemMaterial;
    currentTotals.workCostTotal += itemWork;
    currentTotals.itemsCount += 1;

    totalsByPosition.set(item.client_position_id, currentTotals);
  }

  // Fail-closed: хотя бы одна строка без курса → позиции/итоги тендера не
  // рассчитаны. Возвращаем исходные boqItems (с валютой) для экранного Alert.
  if (missing.length > 0) {
    return {
      positions: [],
      referenceTotal: 0,
      boqItems,
      missingCurrencies: dedupeCurrencies(missing),
    };
  }

  const positions = clientPositions.map((position) => {
    const totals = totalsByPosition.get(position.id);
    const baseTotal = totals?.baseTotal || 0;
    const commercialTotal = totals?.commercialTotal || 0;

    return {
      ...position,
      base_total: baseTotal,
      commercial_total: commercialTotal,
      material_cost_total: totals?.materialCostTotal || 0,
      work_cost_total: totals?.workCostTotal || 0,
      markup_percentage: baseTotal !== 0 ? commercialTotal / baseTotal : 1,
      items_count: totals?.itemsCount || 0,
    } as PositionWithCommercialCost;
  });

  return {
    positions: applyLeafFlags(positions),
    referenceTotal,
    boqItems: enrichedBoqItems,
    missingCurrencies: [],
  };
}

// Все позиции тендера (Go: /api/v1/tenders/:id/positions/with-costs,
// ORDER BY position_number,id — leaf-flag алгоритм сохраняется).
async function loadClientPositions(tenderId: string): Promise<PositionWithCommercialCost[]> {
  const rows = await fetchPositionsWithCosts(tenderId);
  return rows as unknown as PositionWithCommercialCost[];
}

// Все boq_items тендера (Go: /api/v1/tenders/:id/boq-items-flat).
// Порядок не важен — агрегация по позициям и сумма referenceTotal.
async function loadBoqItems(tenderId: string): Promise<CommerceBoqItem[]> {
  const rows = await listAllBoqItemsForTender(tenderId);
  return rows as unknown as CommerceBoqItem[];
}

async function loadMarkupTacticById(tacticId: string | null | undefined): Promise<CalculationTactic | null> {
  if (!tacticId) {
    return null;
  }

  try {
    const tactic = await getMarkupTactic(tacticId);
    if (!tactic?.sequences) {
      return null;
    }
    return tactic as unknown as CalculationTactic;
  } catch (error) {
    console.warn('Не удалось загрузить тактику наценок для коммерческого расчета:', error);
    return null;
  }
}

async function loadCommerceCalculationContext(tenderId: string): Promise<CommerceCalculationContext> {
  const tender = await getTenderById(tenderId);

  const tenderRates: TenderRates = {
    usd_rate: tender?.usd_rate || 0,
    eur_rate: tender?.eur_rate || 0,
    cny_rate: tender?.cny_rate || 0,
  };

  const [tactic, markupParameters, pricingDistribution, exclusions] = await Promise.all([
    loadMarkupTacticById(tender?.markup_tactic_id),
    loadMarkupParameters(tenderId),
    loadPricingDistribution(tenderId),
    loadSubcontractGrowthExclusions(tenderId),
  ]);

  return {
    tenderRates,
    financial: pickFinancialCalculationInput(tender),
    tactic,
    markupParameters,
    pricingDistribution,
    exclusions,
  };
}

async function loadInsuranceTotal(
  tenderId: string,
): Promise<{
  total: number;
  distributeToRows: boolean;
  zosTotal: number;
  zosDistributeToRows: boolean;
}> {
  // SERVER-computed total (backend/internal/calc.CalculateInsuranceTotal) —
  // клиентская формула не используется. Флаг «Распределить во все строки»
  // гейтит только per-row разнос (server prepared-пайплайн уже учитывает его).
  const data = await loadTenderInsurance(tenderId);
  return {
    total: data?.insurance_total ?? 0,
    distributeToRows: data?.distribute_to_rows ?? true,
    // ЗОС — отдельная сумма и собственный флаг разноса по строкам.
    zosTotal: data?.zos_amount ?? 0,
    zosDistributeToRows: data?.zos_distribute_to_rows ?? true,
  };
}

/**
 * @param isActive вкладка «Форма КП» — активная. Под keep-alive страница остаётся
 *   смонтированной, пока пользователь работает во вкладке позиции, и на каждое
 *   `tender:{id}`-событие (в т.ч. на СОБСТВЕННЫЕ правки BOQ из позиции — self-echo здесь
 *   намеренно не подавляется) гоняла бы полный loadPositions: ~8 запросов + синхронный
 *   проход по ценообразованию над всеми boq_items тендера, конкурируя с активной вкладкой
 *   за коннект и main thread. В фоне помечаем данные как устаревшие и догружаем при возврате.
 */
export function useCommerceData(isActive = true) {
  const [loading, setLoading] = useRealtimeAwareLoading(false);
  const [calculating, setCalculating] = useState(false);
  const [tenders, setTenders] = useState<Tender[]>([]);
  const [selectedTenderId, setSelectedTenderId] = useState<string | undefined>();
  const [selectedTenderTitle, setSelectedTenderTitle] = useState<string | null>(null);
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null);
  const [positions, setPositions] = useState<PositionWithCommercialCost[]>([]);
  const [boqItems, setBoqItems] = useState<CommerceBoqItem[] | null>(null);
  const [markupTactics, setMarkupTactics] = useState<MarkupTactic[]>([]);
  const [selectedTacticId, setSelectedTacticId] = useState<string | undefined>();
  const [tacticChanged, setTacticChanged] = useState(false);
  const [referenceTotal, setReferenceTotal] = useState<number>(0);
  const [insuranceTotal, setInsuranceTotal] = useState<number>(0);
  // Этап 0.1.2.3b.1: единая политика потребления redistribution-статусов
  // (calculated / requires_recalculation / not_configured) — Commerce.tsx
  // берёт из неё Alert и export-гейт, без собственных if-веток по статусу.
  const [redistributionState, setRedistributionState] = useState<RedistributionConsumptionState>(
    resolveRedistributionConsumptionState('not_configured'),
  );
  // Флаг «Распределить во все строки» (страница «Страхование»): server
  // prepared-пайплайн гейтит им per-row разнос; здесь он нужен для display
  // (effInsurance в Commerce.tsx) и экспорта.
  const [distributeToRows, setDistributeToRows] = useState<boolean>(true);
  // ЗОС («Содействие ГП в получении ЗОС») — как страхование, но со своим флагом.
  const [zosTotal, setZosTotal] = useState<number>(0);
  const [zosDistributeToRows, setZosDistributeToRows] = useState<boolean>(true);
  // 0-F2: состояние финансового расчёта выбранного тендера. Источник —
  // per-tender чтение внутри loadPositions, а оно повторяется на realtime
  // tender:<id>, focus/visibility и применении тактики. Строка из списка не
  // годится: loadTenders() зовётся один раз на маунте, и после серверного
  // пересчёта баннер со статусом висел бы до перезагрузки страницы.
  const [tenderFinancial, setTenderFinancial] = useState<FinancialCalculationInput | null>(null);

  // Загрузка списка тендеров и тактик
  useEffect(() => {
    loadTenders();
    loadMarkupTactics();
  }, []);

  // Загрузка позиций при выборе тендера
  useEffect(() => {
    // Сброс именно здесь, а не в loadPositions: иначе гейт экспорта и баннер
    // моргали бы на каждом рефетче (realtime, focus, смена тактики).
    setTenderFinancial(null);
    if (selectedTenderId) {
      loadPositions(selectedTenderId);
    } else {
      setPositions([]);
      setBoqItems(null);
      setReferenceTotal(0);
      setInsuranceTotal(0);
      setDistributeToRows(true);
      setZosTotal(0);
      setZosDistributeToRows(true);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedTenderId]);

  useEffect(() => {
    if (!selectedTenderId) {
      setSelectedTacticId(undefined);
      setTacticChanged(false);
      return;
    }

    const tender = tenders.find(t => t.id === selectedTenderId);
    if (tender?.markup_tactic_id) {
      setSelectedTacticId(tender.markup_tactic_id);
      setTacticChanged(false);
    } else {
      setSelectedTacticId(undefined);
    }
  }, [selectedTenderId, tenders]);

  // Native WS hub — подтягиваем материализованные коммерческие стоимости после
  // серверного авто-пересчёта (смена тактики/наценок шлёт NOTIFY в tender:{id}).
  // Эхо здесь желаемое (recalc асинхронный), поэтому self-echo guard не нужен.
  // Подписку НЕ отключаем в фоне (иначе сигнал потеряется) — только откладываем рефетч.
  const staleRef = useRef(false);
  useRealtimeTopic(
    selectedTenderId ? `tender:${selectedTenderId}` : null,
    () => {
      if (!selectedTenderId) return;
      if (!isActive) {
        staleRef.current = true;
        return;
      }
      void loadPositions(selectedTenderId);
    },
    !!selectedTenderId,
  );

  // Возврат на вкладку — догружаем, если пока были скрыты пришли события.
  useEffect(() => {
    if (isActive && staleRef.current && selectedTenderId) {
      staleRef.current = false;
      void loadPositions(selectedTenderId);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isActive, selectedTenderId]);

  const loadTenders = async () => {
    try {
      const data = await fetchTenders();
      setTenders(data || []);
    } catch (error) {
      console.error('Ошибка загрузки тендеров:', error);
      message.error('Не удалось загрузить список тендеров');
    }
  };

  const loadMarkupTactics = async () => {
    try {
      const data = await listMarkupTactics();
      setMarkupTactics((data || []) as unknown as MarkupTactic[]);
    } catch (error) {
      console.error('Ошибка загрузки тактик наценок:', error);
      message.error('Не удалось загрузить список тактик');
    }
  };

  const loadPositions = async (tenderId: string) => {
    setLoading(true);
    setBoqItems(null);

    try {
      const [aggregated, nextInsurance] = await Promise.all([
        (async (): Promise<{
          result: AggregatedPositionLoadResult;
          financial: FinancialCalculationInput | null;
        }> => {
          const [clientPositions, allBoqItems, calculationContext] = await Promise.all([
            loadClientPositions(tenderId),
            loadBoqItems(tenderId),
            loadCommerceCalculationContext(tenderId),
          ]);

          return {
            result: buildPositionsFromBoqItems(clientPositions, allBoqItems, calculationContext),
            financial: calculationContext.financial,
          };
        })(),
        loadInsuranceTotal(tenderId),
      ]);

      setPositions(aggregated.result.positions);
      setReferenceTotal(aggregated.result.referenceTotal);
      setInsuranceTotal(nextInsurance.total);
      setDistributeToRows(nextInsurance.distributeToRows);
      setZosTotal(nextInsurance.zosTotal);
      setZosDistributeToRows(nextInsurance.zosDistributeToRows);
      setBoqItems(aggregated.result.boqItems);
      setTenderFinancial(aggregated.financial);
    } catch (error) {
      console.error('Ошибка загрузки позиций:', error);
      message.error('Не удалось загрузить позиции заказчика');
    } finally {
      setLoading(false);
    }
  };

  // Этап 0.1.2.3b: единственный источник per-position сумм работ + страхования —
  // SERVER prepared projection (GET /api/v1/redistributions → prepared, тот же
  // backend/internal/calc, что и при save). Commerce НЕ вызывает клиентский
  // pipeline (applyRedistributionPipeline/buildResultRows/…): при status !==
  // calculated или отсутствии prepared остаётся live-calc без redistribution.
  useEffect(() => {
    if (!selectedTenderId || !selectedTacticId) return;
    if (positions.length === 0) return;

    let cancelled = false;

    (async () => {
      let snapshot: Awaited<ReturnType<typeof loadRedistributionResults>> = null;
      try {
        snapshot = await loadRedistributionResults(selectedTenderId, selectedTacticId);
      } catch (error) {
        console.warn('Не удалось загрузить снимок перераспределения для Commerce:', error);
        snapshot = null;
      }
      if (cancelled) return;

      // Этап 0.1.2.3b.1: единая политика. not_configured ≠
      // requires_recalculation: во втором случае база остаётся видимой ТОЛЬКО
      // как «до перераспределения», final-итоги недоступны, экспорт блокирован
      // (гейт в Commerce.tsx по redistributionState).
      const state = resolveRedistributionConsumptionState(
        snapshot?.status ?? 'not_configured',
        snapshot?.reason,
        snapshot?.message,
      );
      setRedistributionState(state);

      const prepared = state.finalValuesAvailable ? snapshot?.prepared : undefined;
      if (!prepared || prepared.rows.length === 0) {
        // Prepared недоступен (not_configured ИЛИ requires_recalculation):
        // снять пометки redistribution — отображаемые значения являются БАЗОЙ
        // (до перераспределения), не финалом; final-семантику решает state.
        setPositions((prev) =>
          prev.some((p) => p.from_redistribution)
            ? prev.map((p) => ({
                ...p,
                insurance_share: undefined,
                zos_share: undefined,
                from_redistribution: false,
              }))
            : prev,
        );
        return;
      }

      // Только копирование серверных значений — никакой финансовой математики.
      const byId = new Map(prepared.rows.map((r) => [r.position_id, r]));

      setPositions((prev) =>
        prev.map((p) => {
          const row = byId.get(p.id);
          if (!row) return p;
          const newWorkCost = row.work_cost_rounded; // pre-insurance (как раньше)
          // Сохраняем согласованность производных полей: commercial_total =
          // material_cost_total + work_cost_total (без страхования — оно
          // отображается как отдельная надбавка через insurance_share).
          const newCommercialTotal = (p.material_cost_total || 0) + newWorkCost;
          const newMarkup =
            (p.base_total || 0) !== 0 ? newCommercialTotal / (p.base_total || 1) : 1;
          return {
            ...p,
            work_cost_total: newWorkCost,
            commercial_total: newCommercialTotal,
            markup_percentage: newMarkup,
            insurance_share: row.insurance_amount,
            // undefined, если сервер (старый бэкенд) поле не прислал → фолбэк в таблице.
            zos_share: row.zos_amount,
            from_redistribution: true,
          };
        }),
      );
    })();

    return () => {
      cancelled = true;
    };
    // positions.length достаточно для триггера «позиции готовы»; полный объект positions
    // умышленно опущен, чтобы не зациклить эффект (мы сами вызываем setPositions внутри).
  }, [selectedTenderId, selectedTacticId, positions.length]);

  const handleTacticChange = (tacticId: string) => {
    setSelectedTacticId(tacticId);
    // Проверяем, изменилась ли тактика относительно сохраненной в тендере
    const tender = tenders.find(t => t.id === selectedTenderId);
    setTacticChanged(tacticId !== tender?.markup_tactic_id);
  };

  const syncTenderMarkupTactic = (tenderId: string, tacticId: string) => {
    setTenders((prevTenders) =>
      prevTenders.map((tender) =>
        tender.id === tenderId
          ? { ...tender, markup_tactic_id: tacticId }
          : tender
      )
    );
  };

  // Рассчитываем итоговые суммы
  const totals = useMemo(() => {
    let baseTotal = 0;
    let commercialTotal = 0;

    for (const position of positions) {
      baseTotal += position.base_total || 0;
      commercialTotal += position.commercial_total || 0;
    }

    const difference = commercialTotal - baseTotal;
    const markupPercentage = baseTotal !== 0 ? (difference / baseTotal) * 100 : 0;

    return {
      base: baseTotal,
      commercial: commercialTotal,
      difference,
      markupPercentage
    };
  }, [positions]);

  return {
    loading,
    calculating,
    setCalculating,
    tenders,
    selectedTenderId,
    setSelectedTenderId,
    selectedTenderTitle,
    setSelectedTenderTitle,
    selectedVersion,
    setSelectedVersion,
    positions,
    boqItems,
    setPositions,
    markupTactics,
    selectedTacticId,
    setSelectedTacticId,
    tacticChanged,
    setTacticChanged,
    loadTenders,
    loadPositions,
    handleTacticChange,
    syncTenderMarkupTactic,
    totals,
    referenceTotal,
    insuranceTotal,
    redistributionState,
    distributeToRows,
    zosTotal,
    zosDistributeToRows,
    tenderFinancial,
  };
}
