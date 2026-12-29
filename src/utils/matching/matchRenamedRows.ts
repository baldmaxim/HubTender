/**
 * Фаза 4: строки, которые заказчик переписал другими словами.
 *
 * Расстояние Левенштейна таких пар не видит: у «Водоизоляционный ковер ИКОПАЛ в 2 слоя» и
 * «Гидроизоляция рулонная битумная оклеечная в 2 слоя» схожесть ниже 40%. Здесь учитываются
 * место в структуре и смысл: пара ищется только среди оставшихся строк одного и того же раздела
 * (ближайший сопоставленный родитель), с той же единицей, по виду слоя или по общим редким словам.
 *
 * Фаза только добавляет пары к уже найденным и никогда их не меняет.
 */

import { detectWorkKind } from './workKinds';

export interface RenamedRow {
  workName: string;
  unitCode: string;
  volume: number | null;
  level: number;
  /** В строке старой версии есть расценки — при равных кандидатах выгоднее перенести её. */
  hasCosts: boolean;
}

export interface RenamedPair {
  oldIdx: number;
  newIdx: number;
  /** Схожесть наименований по словам, 0..1 */
  similarity: number;
}

/** Доля общих слов (по весу) от более короткого наименования: выше — это одна и та же строка. */
const MIN_SHARED_WORDS = 0.6;
/** Более короткое наименование целиком вошло в длинное — первое слово может не совпадать. */
const MIN_CONTAINED_WORDS = 0.85;
/** Для вида слоя при изменившемся объёме нужны ещё и общие слова. */
const MIN_SHARED_WORDS_SAME_KIND = 0.4;
/** Насколько слабее может быть соседний кандидат, чтобы всё ещё спорить за ту же строку. */
const EVIDENCE_MARGIN = 0.05;
/** Из равных кандидатов берём строку, где есть что переносить. */
const COSTS_BONUS = 0.1;
/** Относительная разница объёмов, при которой объём считается прежним. */
const VOLUME_TOLERANCE = 0.005;
/** Раздел крупнее (старые × новые строки) пропускается: там структура не помогает. */
const MAX_GROUP_PAIRS = 40_000;

const WORD_ENDING = /(ами|ями|ого|его|ому|ему|ыми|ими|ая|яя|ое|ее|ые|ие|ый|ий|ой|ей|ов|ев|ам|ям|ах|ях|ом|ем|а|я|о|е|ы|и|у|ю|ь|й)$/;
const STEM_LENGTH = 7;

/** Оставшиеся без пары строки одного раздела. */
interface Group {
  oldIdxs: number[];
  newIdxs: number[];
}

interface Profile {
  tokens: Set<string>;
  head: string | null;
  kind: string | null;
  isHeader: boolean;
  weight: number;
}

interface Candidate {
  /** Место строк среди оставшихся в разделе */
  o: number;
  n: number;
  similarity: number;
  /** Насколько совпал смысл — без объёма и длины наименования */
  evidence: number;
  rank: number;
  /** Сдвиг относительно порядка строк в разделе */
  offset: number;
  volumeKept: boolean;
}

/** Значимые слова по порядку: основы слов от 3 букв и обозначения с цифрами («м150», «100х100»). */
function tokenize(workName: string): string[] {
  const words = workName.toLowerCase().replace(/ё/g, 'е').match(/[a-zа-я0-9]+/g) ?? [];
  return words
    .filter(word => word.length >= 3)
    .map(word => {
      if (/\d/.test(word)) return word;
      const stem = word.replace(WORD_ENDING, '');
      return (stem.length >= 3 ? stem : word).slice(0, STEM_LENGTH);
    });
}

/** Индекс родителя каждой строки по уровням иерархии (-1 — верхний уровень). */
function buildParents(rows: RenamedRow[]): Int32Array {
  const parents = new Int32Array(rows.length).fill(-1);
  const stack: number[] = [];
  rows.forEach((row, idx) => {
    while (stack.length > 0 && rows[stack[stack.length - 1]].level >= row.level) stack.pop();
    if (stack.length > 0) parents[idx] = stack[stack.length - 1];
    stack.push(idx);
  });
  return parents;
}

/**
 * Оставшиеся строки по ближайшему сопоставленному родителю. Промежуточные заголовки, которые
 * заказчик добавил или убрал, при этом не мешают. Строки без такого родителя не участвуют:
 * без структуры похожее наименование ничего не доказывает.
 */
function groupLeftovers(
  oldRows: RenamedRow[],
  newRows: RenamedRow[],
  newToOld: ArrayLike<number>,
  oldUsed: ArrayLike<number>
): Group[] {
  const groups = new Map<number, Group>();
  const groupOf = (oldParent: number) => {
    const group = groups.get(oldParent) ?? { oldIdxs: [], newIdxs: [] };
    groups.set(oldParent, group);
    return group;
  };

  const oldParents = buildParents(oldRows);
  oldRows.forEach((_, idx) => {
    if (oldUsed[idx]) return;
    let parent = oldParents[idx];
    while (parent >= 0 && !oldUsed[parent]) parent = oldParents[parent];
    if (parent >= 0) groupOf(parent).oldIdxs.push(idx);
  });

  const newParents = buildParents(newRows);
  newRows.forEach((_, idx) => {
    if (newToOld[idx] >= 0) return;
    let parent = newParents[idx];
    while (parent >= 0 && newToOld[parent] < 0) parent = newParents[parent];
    if (parent >= 0) groupOf(newToOld[parent]).newIdxs.push(idx);
  });

  return [...groups.values()].filter(({ oldIdxs, newIdxs }) => {
    const size = oldIdxs.length * newIdxs.length;
    return size > 0 && size <= MAX_GROUP_PAIRS;
  });
}

/** Вес слова: чем реже оно в обеих версиях, тем больше доказывает («пеностекло» против «толщиной»). */
function buildWordWeights(rows: RenamedRow[]): (tokens: Iterable<string>) => number {
  const frequency = new Map<string, number>();
  for (const row of rows) {
    for (const token of new Set(tokenize(row.workName))) {
      frequency.set(token, (frequency.get(token) ?? 0) + 1);
    }
  }
  return tokens => {
    let sum = 0;
    for (const token of tokens) sum += Math.log(1 + rows.length / (frequency.get(token) ?? 1));
    return sum;
  };
}

/** Объём тот же. Объёмы 0, 1 и пустой стоят у множества строк подряд и ничего не доказывают. */
function isVolumeKept(left: number | null, right: number | null): boolean {
  if (left === null || right === null || right === 0 || right === 1) return false;
  return Math.abs(left - right) <= VOLUME_TOLERANCE * Math.max(Math.abs(left), Math.abs(right));
}

/**
 * Когда объём изменился, а похожих строк несколько, пара верна только при равном их числе:
 * тогда решает порядок. 12 строк «Устройство колонн», разбитые заказчиком на 27, так не разложить —
 * расчёт на 7 000 м³ попал бы в строку на 85 м³.
 */
function dropAmbiguous(candidates: Candidate[]): Candidate[] {
  const byOld = new Map<number, Candidate[]>();
  const byNew = new Map<number, Candidate[]>();
  for (const candidate of candidates) {
    byOld.set(candidate.o, [...(byOld.get(candidate.o) ?? []), candidate]);
    byNew.set(candidate.n, [...(byNew.get(candidate.n) ?? []), candidate]);
  }
  const countRivals = (list: Candidate[] | undefined, evidence: number) =>
    (list ?? []).filter(rival => rival.evidence >= evidence - EVIDENCE_MARGIN).length;

  return candidates.filter(({ o, n, evidence }) =>
    countRivals(byOld.get(o), evidence) === countRivals(byNew.get(n), evidence));
}

export function matchRenamedRows(
  oldRows: RenamedRow[],
  newRows: RenamedRow[],
  newToOld: ArrayLike<number>,
  oldUsed: ArrayLike<number>
): RenamedPair[] {
  const groups = groupLeftovers(oldRows, newRows, newToOld, oldUsed);
  if (groups.length === 0) return [];

  const weigh = buildWordWeights([...oldRows, ...newRows]);
  const buildProfile = (rows: RenamedRow[], idx: number): Profile => {
    const words = tokenize(rows[idx].workName);
    const tokens = new Set(words);
    return {
      tokens,
      head: words[0] ?? null,
      kind: detectWorkKind(rows[idx].workName),
      isHeader: idx + 1 < rows.length && rows[idx + 1].level > rows[idx].level,
      weight: weigh(tokens),
    };
  };

  /** Кандидат, если строки похожи по смыслу, иначе null. */
  const compare = (oldRow: RenamedRow, newRow: RenamedRow, left: Profile, right: Profile) => {
    if (left.isHeader !== right.isHeader) return null;
    if (oldRow.unitCode && newRow.unitCode && oldRow.unitCode !== newRow.unitCode) return null;
    // Разные виды слоя не пара, даже если слова общие: праймер не должен занять строку гидроизоляции.
    if (left.kind !== null && right.kind !== null && left.kind !== right.kind) return null;

    const shared = weigh([...left.tokens].filter(token => right.tokens.has(token)));
    const shorter = Math.min(left.weight, right.weight);
    const contained = shorter > 0 ? shared / shorter : 0;

    const volumeKept = isVolumeKept(oldRow.volume, newRow.volume);
    const sameKind = left.kind !== null && left.kind === right.kind;
    const sameHead = left.head !== null && left.head === right.head;
    const isInside = contained >= MIN_CONTAINED_WORDS && Math.min(left.tokens.size, right.tokens.size) >= 2;
    const accepted =
      isInside ||
      (sameKind && (volumeKept || contained >= MIN_SHARED_WORDS_SAME_KIND)) ||
      (sameHead && contained >= MIN_SHARED_WORDS);
    if (!accepted) return null;

    const similarity = shorter > 0 ? (2 * shared) / (left.weight + right.weight) : 0;
    const evidence = (sameKind || isInside ? 1 : 0) + contained;
    return { similarity, evidence, volumeKept, rank: evidence + similarity + (oldRow.hasCosts ? COSTS_BONUS : 0) };
  };

  const pairs: RenamedPair[] = [];
  for (const { oldIdxs, newIdxs } of groups) {
    const newProfiles = newIdxs.map(idx => buildProfile(newRows, idx));
    const candidates: Candidate[] = [];
    oldIdxs.forEach((oldIdx, o) => {
      const left = buildProfile(oldRows, oldIdx);
      newIdxs.forEach((newIdx, n) => {
        const found = compare(oldRows[oldIdx], newRows[newIdx], left, newProfiles[n]);
        if (found) candidates.push({ ...found, o, n, offset: Math.abs(o / oldIdxs.length - n / newIdxs.length) });
      });
    });
    candidates.sort((left, right) => right.rank - left.rank || left.offset - right.offset || left.n - right.n);

    const oldTaken = new Set<number>();
    const newTaken = new Set<number>();
    const isFree = ({ o, n }: Candidate) => !oldTaken.has(o) && !newTaken.has(n);
    const take = (list: Candidate[]) => {
      for (const candidate of list) {
        if (!isFree(candidate)) continue;
        const { o, n, similarity } = candidate;
        oldTaken.add(o);
        newTaken.add(n);
        pairs.push({ oldIdx: oldIdxs[o], newIdx: newIdxs[n], similarity });
      }
    };
    // Сначала строки с прежним объёмом, затем из оставшихся — только однозначные.
    take(candidates.filter(candidate => candidate.volumeKept));
    take(dropAmbiguous(candidates.filter(isFree)));
  }
  return pairs;
}
