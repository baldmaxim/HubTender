// Фиксированные разделы БСМ по образцу «Приложение №5. Базовая стоимость материалов»
// и правило «затрата → раздел». Номера разделов закреплены: пустые не выводятся,
// но номера остальных не сдвигаются.

export type BsmSectionCode =
  | '1' | '2' | '3' | '4'
  | '5.1' | '5.2' | '5.3' | '5.4' | '5.5' | '5.6' | '5.7' | '5.8'
  | '6' | '7' | '8' | '9' | '10' | '11';

export interface IBsmSection {
  code: BsmSectionCode;
  title: string;
}

/** Разделы с материалами в порядке вывода (раздел 5 — только подразделы 5.1…5.8). */
export const BSM_SECTIONS: readonly IBsmSection[] = [
  { code: '1', title: 'Монолит' },
  { code: '2', title: 'Кладка' },
  { code: '3', title: 'Гидроизоляция и кровля' },
  { code: '4', title: 'Фасады' },
  { code: '5.1', title: 'Водоснабжение' },
  { code: '5.2', title: 'Пожаротушение' },
  { code: '5.3', title: 'Канализация' },
  { code: '5.4', title: 'Отопление' },
  { code: '5.5', title: 'Вентиляция' },
  { code: '5.6', title: 'Кондиционирование' },
  { code: '5.7', title: 'Электроснабжение' },
  { code: '5.8', title: 'Слаботочные системы' },
  { code: '6', title: 'Отделка' },
  { code: '7', title: 'Двери, люки и ворота' },
  { code: '8', title: 'Технологические решения' },
  { code: '9', title: 'Вертикальный транспорт' },
  { code: '10', title: 'Благоустройство' },
  { code: '11', title: 'Прочие материалы' },
];

/** Название объемлющего раздела 5 (заголовок перед подразделами). */
export const BSM_ENGINEERING_TITLE = 'Инженерные системы';

/** Нормализация для сопоставления: нижний регистр, ё→е, пробелы схлопнуты. */
export const normalizeBsmText = (value: string | null | undefined): string =>
  (value ?? '').toLowerCase().replace(/ё/g, 'е').replace(/\s+/g, ' ').trim();

const hasAny = (text: string, stems: readonly string[]): boolean => stems.some((s) => text.includes(s));

// \b не работает с кириллицей — границы слова задаём явно.
const ITP_WORD = /(^|[^а-яa-z0-9])итп($|[^а-яa-z0-9])/;

const resolveEngineering = (cc: string, dcc: string): BsmSectionCode => {
  if (cc.includes('электрич')) return '5.7';
  if (cc.includes('слаботоч')) return '5.8';
  if (dcc.includes('пожаротуш')) return '5.2';
  if (hasAny(dcc, ['кондиц', 'холодоснаб'])) return '5.6';
  if (dcc.includes('водоснабж')) return '5.1';
  if (hasAny(dcc, ['канализ', 'водоотвед'])) return '5.3';
  if (hasAny(dcc, ['отоплен', 'теплоснаб', 'теплов']) || ITP_WORD.test(dcc)) return '5.4';
  if (hasAny(dcc, ['вентиляц', 'дымоудал', 'подпор'])) return '5.5';
  return '11';
};

const resolveMockup = (dcc: string): BsmSectionCode => {
  if (dcc.includes('фасад')) return '4';
  if (hasAny(dcc, ['отделоч', 'отделк'])) return '6';
  if (dcc.includes('благоустр')) return '10';
  return '11';
};

/** Раздел БСМ по категории затрат и детальной затрате (первое совпадение). */
export const resolveBsmSection = (
  costCategoryName: string | null,
  detailName: string | null,
): BsmSectionCode => {
  const cc = normalizeBsmText(costCategoryName);
  const dcc = normalizeBsmText(detailName);
  if (!cc) return '11';
  if (cc.startsWith('вис') || cc.startsWith('наружн')) return resolveEngineering(cc, dcc);
  if (cc.includes('мокап')) return resolveMockup(dcc);
  if (hasAny(cc, ['монолит', 'котлован', 'виброзащ', 'металлическ'])) return '1';
  if (hasAny(cc, ['кладоч', 'кладк'])) return '2';
  if (hasAny(cc, ['гидроизол', 'кровл'])) return '3';
  if (cc.includes('фасад')) return '4';
  if (hasAny(cc, ['отделоч', 'отделк'])) return '6';
  if (hasAny(cc, ['двер', 'люк', 'ворот'])) return '7';
  if (cc.includes('технолог')) return hasAny(dcc, ['вертикальн', 'лифт']) ? '9' : '8';
  if (cc.includes('благоустр')) return '10';
  return '11';
};
