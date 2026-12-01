import type { IQaQuestionItem } from '../../../../lib/api/tenderQa.types';

/** Синтетическая первая строка таблицы — форма добавления вопроса. */
export interface IDraftRowMarker {
  id: '__draft__';
  draft: true;
}

export type TQuestionRow = IQaQuestionItem | IDraftRowMarker;

export const DRAFT_ROW_ID = '__draft__';
export const DRAFT_ROW: IDraftRowMarker = { id: DRAFT_ROW_ID, draft: true };

export const isDraftRow = (row: TQuestionRow): row is IDraftRowMarker => 'draft' in row;
