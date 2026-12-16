import { useEffect, useState } from 'react';
import type { TenderRegistryWithRelations, TenderStatus, ConstructionScope } from '../../../lib/types';
import { useRealtimeTopic } from '../../../lib/realtime/useRealtimeTopic';
import { useRealtimeAwareLoading } from '../../../lib/realtime/useRealtimeAwareLoading';
import {
  fetchTenderRegistryWithRelations,
  fetchTenderStatuses,
  fetchConstructionScopes,
  fetchTenderNumbers,
  fetchRelatedTendersByNumbers,
} from '../../../lib/api/tenderRegistry';
import { dedupeTenderRegistry } from '../utils/tenderRegistryDedupe';

export const useTenderData = () => {
  const [tenders, setTenders] = useState<TenderRegistryWithRelations[]>([]);
  const [statuses, setStatuses] = useState<TenderStatus[]>([]);
  const [constructionScopes, setConstructionScopes] = useState<ConstructionScope[]>([]);
  const [tenderNumbers, setTenderNumbers] = useState<string[]>([]);
  const [loading, setLoading] = useRealtimeAwareLoading(false);

  const fetchTenders = async () => {
    setLoading(true);
    try {
      const data = await fetchTenderRegistryWithRelations();
      const tendersData = dedupeTenderRegistry(data);

      // Сумму КП до догрузки версий берём из прошлого ответа — иначе при каждом
      // фоновом обновлении суммы мигают «—».
      setTenders((prev) => {
        const prevTotals = new Map(prev.map((tender) => [tender.id, tender.total_cost]));
        return tendersData.map((tender) => ({
          ...tender,
          total_cost: tender.manual_total_cost ?? prevTotals.get(tender.id) ?? null,
        }));
      });
      setLoading(false);

      const tendersWithNumbers = tendersData.filter((t) => t.tender_number);
      const tenderIdMap = new Map<string, string>();
      const grandTotalMap = new Map<string, number>();

      if (tendersWithNumbers.length > 0) {
        const numbers = tendersWithNumbers
          .map((t) => t.tender_number)
          .filter((tn): tn is string => tn != null);
        const relatedTenders = await fetchRelatedTendersByNumbers(numbers);

        if (relatedTenders.length > 0) {
          const sorted = [...relatedTenders].sort((a, b) => (b.version || 0) - (a.version || 0));
          sorted.forEach((rt) => {
            if (rt.tender_number && !tenderIdMap.has(rt.tender_number)) {
              tenderIdMap.set(rt.tender_number, rt.id);
            }
            grandTotalMap.set(rt.id, rt.cached_grand_total || 0);
          });
        }
      }

      const updatedTenders = tendersData.map((tender) => {
        if (tender.manual_total_cost != null) {
          return { ...tender, total_cost: tender.manual_total_cost };
        }

        if (tender.tender_number && tenderIdMap.has(tender.tender_number)) {
          const tenderId = tenderIdMap.get(tender.tender_number)!;
          return { ...tender, total_cost: grandTotalMap.get(tenderId) ?? null };
        }

        return { ...tender, total_cost: null };
      });

      setTenders(updatedTenders);
    } catch {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchTenders();
    fetchTenderStatuses().then(setStatuses).catch(() => setStatuses([]));
    fetchConstructionScopes().then(setConstructionScopes).catch(() => setConstructionScopes([]));
    fetchTenderNumbers().then(setTenderNumbers).catch(() => setTenderNumbers([]));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Перечень меняют другие пользователи и Telegram-бот (запись звонка из чата):
  // без обновления открытая страница перезаписала бы хронологию старой копией.
  useRealtimeTopic('tenders', () => {
    void fetchTenders();
  });

  return { tenders, statuses, constructionScopes, tenderNumbers, loading, refetch: fetchTenders };
};
