import type { Tender, TenderRegistryWithRelations } from '../../../../lib/types';
import { getKanbanColumn, type KanbanColumnKey } from '../../../Tenders/utils/tenderKanban';
import { dedupeTenderRegistry } from '../../../Tenders/utils/tenderRegistryDedupe';

/**
 * Статус тендера из «Перечня тендеров» (колонка канбана) для каждой версии.
 * Связь — по trim(tender_number). «В работе» (calc) показываем только на последней
 * версии номера (максимум среди всех тендеров списка), остальные колонки — на каждой.
 * Нет номера или строки в перечне — статуса нет (ключа в Map нет).
 */
export const buildRegistryStatusByTenderId = (
  tenders: Tender[],
  registry: TenderRegistryWithRelations[]
): Map<string, KanbanColumnKey> => {
  const columnByNumber = new Map<string, KanbanColumnKey>();
  dedupeTenderRegistry(registry).forEach((row) => {
    const number = row.tender_number?.trim();
    if (number) columnByNumber.set(number, getKanbanColumn(row));
  });

  const maxVersionByNumber = new Map<string, number>();
  tenders.forEach((tender) => {
    const number = tender.tender_number?.trim();
    if (!number) return;
    const version = tender.version ?? 1;
    if (version > (maxVersionByNumber.get(number) ?? 0)) maxVersionByNumber.set(number, version);
  });

  const result = new Map<string, KanbanColumnKey>();
  tenders.forEach((tender) => {
    const number = tender.tender_number?.trim();
    if (!number) return;
    const column = columnByNumber.get(number);
    if (!column) return;
    if (column === 'calc' && (tender.version ?? 1) !== maxVersionByNumber.get(number)) return;
    result.set(tender.id, column);
  });

  return result;
};
