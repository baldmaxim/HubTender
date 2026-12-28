import type { ITenderKpFile } from '../../../../lib/api/tenderKp';
import { folderLabel, groupKpFiles } from './kpFormat';

// Тексты для копирования постоянных ссылок на файлы КП (без React).

/** file_id → url постоянной ссылки. */
export type KpLinkMap = ReadonlyMap<string, string>;

export type IKpLinkFile = Pick<ITenderKpFile, 'id' | 'folder' | 'file_name'>;

export interface IKpLinkBlock {
  text: string;
  /** Сколько ссылок попало в текст. */
  count: number;
  /** Сколько файлов в блоке (у части ссылки может ещё не быть). */
  total: number;
}

/** Адрес без протокола — для показа. */
export const shortKpUrl = (url: string): string => url.replace(/^https?:\/\//i, '');

/** Строки «имя<TAB>url»: в Excel вставляются двумя колонками. Файлы без ссылки пропускаются. */
const fileLines = (files: IKpLinkFile[], links: KpLinkMap): string[] =>
  files.flatMap((f) => {
    const url = links.get(f.id);
    return url ? [`${f.file_name}\t${url}`] : [];
  });

/** Блок одного раздела. */
export const kpSectionText = (files: IKpLinkFile[], links: KpLinkMap): IKpLinkBlock => {
  const lines = fileLines(files, links);
  return { text: lines.join('\n'), count: lines.length, total: files.length };
};

/** Все разделы: название раздела отдельной строкой, его строки, между разделами пустая строка. */
export const kpAllSectionsText = (files: IKpLinkFile[], links: KpLinkMap): IKpLinkBlock => {
  const sections = groupKpFiles(files).flatMap((g) => {
    const lines = fileLines(g.files, links);
    return lines.length > 0 ? [[folderLabel(g.folder), ...lines].join('\n')] : [];
  });
  return { text: sections.join('\n\n'), count: fileLines(files, links).length, total: files.length };
};

export const kpCopiedMessage = ({ count, total }: IKpLinkBlock): string =>
  count < total ? `Скопировано ссылок: ${count} из ${total}` : `Скопировано ссылок: ${count}`;
