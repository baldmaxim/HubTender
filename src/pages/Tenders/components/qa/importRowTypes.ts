import type { IQaAnswer, IQaQuestionItem } from '../../../../lib/api/tenderQa.types';
import type { IQaImportRow, IQaImportRowPatch, IQaPackage } from '../../../../lib/api/tenderQaPackages.types';

/** Всё, что нужно ячейкам строки импорта (таблица и карточки). */
export interface IImportRowEditing {
  tenderNumber: string;
  /** Исходящие вопросы тендера — варианты привязки. */
  questions: IQaQuestionItem[];
  packages: IQaPackage[];
  /** Строки, по которым идёт запрос. */
  busyIds: ReadonlySet<string>;
  onPatch: (row: IQaImportRow, patch: IQaImportRowPatch) => void;
  /** Ответы вопроса (лениво, с кэшем) — для «Тот же ответ, что…». */
  loadAnswers: (questionId: string) => Promise<IQaAnswer[]>;
}

/** Строку после подтверждения/пропуска/…: править нельзя. */
export const isRowLocked = (row: IQaImportRow): boolean => row.decision === 'confirmed';
