// Типы API пакетов вопросов и импорта ответов заказчика (только координатор).
// Контракт — docs/TENDER_QA.md §3 «JSON пакетов и импорта»
// (backend/internal/repository/tender_qa_package_types.go, tender_qa_import_types.go).

import type { IQaAttachmentMeta } from './tenderQa.types';

export type QaPackageStatus = 'formed' | 'sent' | 'cancelled';

export interface IQaPackageItem {
  question_id: string;
  question_seq: number;
  question_status: string;
  form_no: number;
  external_id: string;
  version_no: number;
  active: boolean;
  text_snapshot: string;
  ref_snapshot: string | null;
  basis_snapshot: string | null;
  note_snapshot: string | null;
}

export interface IQaPackage {
  id: string;
  tender_number: string;
  number: number;
  public_id: string;
  status: QaPackageStatus;
  is_legacy: boolean;
  template_version: string;
  include_notes: boolean;
  include_attachments: boolean;
  file_name: string | null;
  file_sha256: string | null;
  has_file: boolean;
  formed_at: string;
  formed_by: string | null;
  formed_by_name: string | null;
  sent_at: string | null;
  sent_by: string | null;
  sent_by_name: string | null;
  /** YYYY-MM-DD. */
  sent_date: string | null;
  outgoing_ref: string | null;
  cancelled_at: string | null;
  cancelled_by: string | null;
  cancelled_by_name: string | null;
  cancel_reason: string | null;
  row_version: number;
  created_at: string;
  items_count: number;
  items: IQaPackageItem[];
}

export interface IQaPackageCreate {
  /** Порядок массива = порядок строк на форме. */
  question_ids: string[];
  include_notes?: boolean;
  include_attachments?: boolean;
}

export interface IQaPackageSend {
  /** YYYY-MM-DD (без зоны — сервер трактует как МСК). */
  sent_date?: string;
  outgoing_ref?: string;
}

export type QaSourceKind = 'xlsx' | 'email';
export type QaSourceStatus = 'draft' | 'confirmed';

/** Колонки ответного Excel: индексы 0-based, -1 — колонки нет. */
export type QaImportColumnKey = 'form_no' | 'external_id' | 'question' | 'ref' | 'answer';
export type IQaImportColumns = Record<QaImportColumnKey, number>;

export interface IQaSource {
  id: string;
  tender_number: string;
  kind: QaSourceKind;
  status: QaSourceStatus;
  file_name: string | null;
  file_sha256: string | null;
  sheet_name: string | null;
  header_row: number | null;
  column_map: Partial<IQaImportColumns> | null;
  package_id: string | null;
  package_number: number | null;
  email_from: string | null;
  email_subject: string | null;
  email_date: string | null;
  received_at: string | null;
  email_message_id: string | null;
  email_link: string | null;
  /** В списке null. */
  email_text: string | null;
  row_version: number;
  created_at: string;
  created_by: string | null;
  created_by_name: string | null;
  rows_total: number;
  rows_pending: number;
  rows_confirmed: number;
}

export type QaMatchResult = 'exact' | 'review' | 'duplicate' | 'error' | 'empty';
export type QaRowDecision = 'pending' | 'deferred' | 'skipped' | 'confirmed';
export type QaAnswerKind = 'full' | 'partial';

export interface IQaImportCandidate {
  question_id: string;
  seq: number;
  score: number;
  reason: string;
  text: string;
}

export interface IQaImportRow {
  id: string;
  source_id: string;
  locator: string;
  raw: unknown;
  form_no: number | null;
  external_id: string | null;
  question_text: string | null;
  ref_text: string | null;
  answer_text: string | null;
  package_id: string | null;
  package_number: number | null;
  proposed_question_ids: string[];
  candidates: IQaImportCandidate[];
  match_result: QaMatchResult | null;
  match_reason: string | null;
  decision: QaRowDecision;
  answer_kind: QaAnswerKind;
  binding_confirmed: boolean;
  merge_into_answer_id: string | null;
  confirmed_answer_id: string | null;
  updated_at: string;
  images: IQaAttachmentMeta[];
}

export interface IQaImportSheet {
  name: string;
  rows_preview: string[][];
  detected: { header_row: number; columns: Partial<IQaImportColumns> };
}

export interface IQaXlsxUpload {
  source: IQaSource;
  duplicate: boolean;
  sheets: IQaImportSheet[];
  detected_package_id: string | null;
  package_note: string;
}

export interface IQaImportEmailInput {
  from?: string;
  subject?: string;
  email_date?: string;
  received_at?: string;
  link?: string;
  text: string;
  package_id?: string;
}

export interface IQaImportParseInput {
  sheet?: string;
  header_row?: number;
  columns?: IQaImportColumns;
  package_id?: string;
}

/** Ответ parse и email: источник со строками. */
export interface IQaImportResult {
  source: IQaSource;
  rows: IQaImportRow[];
  package_note: string;
  /** Только у email. */
  duplicate?: boolean;
}

export interface IQaImportDetail {
  source: IQaSource;
  rows: IQaImportRow[];
}

/** PATCH строки: передавайте только изменённые ключи (question_ids сам включает binding_confirmed). */
export interface IQaImportRowPatch {
  question_ids?: string[];
  decision?: 'pending' | 'deferred' | 'skipped';
  answer_kind?: QaAnswerKind;
  package_id?: string | null;
  merge_into_answer_id?: string | null;
}

export interface IQaConfirmResult {
  created: number;
  merged: number;
  versions: number;
  skipped: number;
  skipped_rows: { row_id: string; reason: string }[];
}
