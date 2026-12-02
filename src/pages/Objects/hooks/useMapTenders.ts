import { useEffect, useMemo, useState } from 'react';
import { fetchTenderRegistryWithRelations } from '../../../lib/api/tenderRegistry';
import type { TenderRegistryWithRelations } from '../../../lib/types';
import { parseValidCoordinates } from '../../../utils/parseCoordinates';
import { getKanbanColumn } from '../../Tenders/utils/tenderKanban';

/** Тендер перечня с разобранными координатами — точка слоя на карте. */
export interface IMapTender {
  tender: TenderRegistryWithRelations;
  lat: number;
  lon: number;
  /** Колонка «Выиграли» (по имени статуса, как в канбане перечня). */
  won: boolean;
}

/** Тендеры для слоя карты: не в архиве или выигранные (они лежат в архиве), с координатами. Грузятся, когда слой включён. */
export const useMapTenders = (enabled: boolean): IMapTender[] => {
  const [rows, setRows] = useState<TenderRegistryWithRelations[]>([]);

  useEffect(() => {
    if (!enabled) return undefined;
    let cancelled = false;
    fetchTenderRegistryWithRelations()
      .then((data) => {
        if (!cancelled) setRows(data);
      })
      .catch((e: unknown) => {
        console.warn('Не удалось загрузить тендеры для карты:', e);
      });
    return () => {
      cancelled = true;
    };
  }, [enabled]);

  return useMemo(() => {
    if (!enabled) return [];
    const result: IMapTender[] = [];
    for (const tender of rows) {
      const won = getKanbanColumn(tender) === 'won';
      if (tender.is_archived && !won) continue;
      const coords = parseValidCoordinates(tender.object_coordinates);
      if (!coords) continue;
      result.push({ tender, lat: coords.lat, lon: coords.lon, won });
    }
    return result;
  }, [enabled, rows]);
};
