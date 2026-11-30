// Типы переноса из Google-таблицы (docs/TENDER_QA.md §3 «JSON переноса Google Sheets»).

export type QaLegacySheetKind = 'qa' | 'tz_edit' | 'stu' | 'calc_check' | 'unknown';
export type QaLegacyFileKind = 'legacy_qa' | 'legacy_tz' | 'mixed';
export type QaLegacyDirection = 'outgoing' | 'incoming';

export interface IQaLegacyGroup {
  index: number;
  sent: boolean;
  sent_date: string | null;
  label: string;
  row: number;
}

export interface IQaLegacySheet {
  sheet: string;
  kind: QaLegacySheetKind;
  direction: QaLegacyDirection | '';
  direction_required: boolean;
  header_row: number;
  questions: number;
  answers: number;
  decisions: number;
  clarifications: number;
  skipped_template_rows: number;
  continuation_rows: number;
  groups: IQaLegacyGroup[];
  new: number;
  unchanged: number;
  changed: number;
}

export interface IQaLegacyDisputed {
  sheet: string;
  row: number;
  reason: string;
}

export interface IQaLegacyChangedItem {
  key: string;
  sheet: string;
  row: number;
  what: string;
}

export interface IQaLegacyTotals {
  questions: number;
  answers: number;
  decisions: number;
  clarifications: number;
  skipped_template_rows: number;
  continuation_rows: number;
  disputed: number;
  new: number;
  unchanged: number;
  changed: number;
}

export interface IQaLegacyPreview {
  file_sha256: string;
  kind: QaLegacyFileKind;
  sheets: IQaLegacySheet[];
  disputed: IQaLegacyDisputed[];
  changed_items: IQaLegacyChangedItem[];
  totals: IQaLegacyTotals;
}

export interface IQaLegacyApplyOptions {
  expected_sha256: string;
  apply_changes?: boolean;
  /** Направление листа direction_required; «Не переносить» — лист не передаётся. */
  sheet_direction?: Record<string, QaLegacyDirection>;
}

export interface IQaLegacyCounts {
  questions: number;
  answers: number;
  packages: number;
  clarifications: number;
  attachments: number;
}

export interface IQaLegacySkippedSheet {
  sheet: string;
  reason: string;
}

export interface IQaLegacySkippedItem {
  key: string;
  reason: string;
}

export interface IQaLegacyApplyResult {
  source_id: string;
  created: IQaLegacyCounts;
  updated: IQaLegacyCounts;
  unchanged: number;
  left_for_review: number;
  skipped_sheets: IQaLegacySkippedSheet[];
  skipped_items: IQaLegacySkippedItem[];
}
