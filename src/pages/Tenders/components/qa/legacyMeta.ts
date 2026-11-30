import type { QaLegacyDirection, QaLegacySheetKind } from '../../../../lib/api/tenderQaLegacy.types';

export const LEGACY_SHEET_KIND_LABEL: Record<QaLegacySheetKind, string> = {
  qa: 'Вопросы',
  tz_edit: 'Уточнения: редакция ТЗ',
  calc_check: 'Уточнения: учесть в расчёте',
  stu: 'Несоответствия СТУ/ТУ',
  unknown: 'Не распознан',
};

/** Выбор направления листа: '' — «Не переносить». */
export type LegacyDirectionChoice = QaLegacyDirection | 'skip';

export const LEGACY_DIRECTION_OPTIONS: { value: LegacyDirectionChoice; label: string }[] = [
  { value: 'outgoing', label: 'Наши вопросы заказчику' },
  { value: 'incoming', label: 'Вопросы заказчика к нам' },
  { value: 'skip', label: 'Не переносить' },
];

export const LEGACY_DIRECTION_LABEL: Record<QaLegacyDirection, string> = {
  outgoing: 'Наши вопросы заказчику',
  incoming: 'Вопросы заказчика к нам',
};

/** «2025-03-14» → «14.03.2025»; иное возвращается как есть. */
export const formatLegacyDate = (iso: string | null): string => {
  const m = iso ? /^(\d{4})-(\d{2})-(\d{2})/.exec(iso) : null;
  return m ? `${m[3]}.${m[2]}.${m[1]}` : (iso ?? '');
};
