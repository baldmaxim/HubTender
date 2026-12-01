// Типы API «Вопросы и уточнения» по тендеру. Контракт — /api/v1/tender-qa/{number}/… и
// /api/v1/tender-registry/{id}/qa-anchor (backend/internal/repository/tender_qa_types.go).
// Все записи привязаны к номеру тендера без версии расчёта.

export type QaDirection = 'outgoing' | 'incoming';

export type QaQuestionStatus =
  | 'draft'
  | 'review'
  | 'ready'
  | 'sent'
  | 'partial'
  | 'answered'
  | 'closed'
  | 'withdrawn';

export type QaQuestionAction = 'submit' | 'approve' | 'return' | 'withdraw' | 'close' | 'reopen';

export type QaClarificationKind = 'tz_edit' | 'calc_check';
export type QaExecStatus = 'open' | 'in_progress' | 'done' | 'not_needed';
export type QaAttachmentOwner = 'question' | 'answer' | 'clarification' | 'import_row';

export interface IQaAnchor {
  tender_number: string;
  title: string;
  client_name: string;
  object_address: string | null;
  has_calc_tender: boolean;
  calc_tender_id: string | null;
}

export interface IQaMe {
  is_participant: boolean;
  is_coordinator: boolean;
  user_id: string;
}

export interface IQaUser {
  id: string;
  full_name: string;
}

export interface IQaPosition {
  id: string;
  position_number: number;
  work_name: string;
}

export interface IQaClientPosition {
  id: string;
  position_number: number;
  work_name: string;
}

export interface IQaQuestion {
  id: string;
  tender_number: string;
  seq: number;
  direction: QaDirection;
  status: QaQuestionStatus;
  current_version: number;
  author_id: string | null;
  author_name: string | null;
  responsible_id: string | null;
  responsible_name: string | null;
  text: string;
  section: string | null;
  doc_cipher: string | null;
  doc_sheet: string | null;
  basis: string | null;
  doc_link: string | null;
  external_note: string | null;
  internal_note: string | null;
  parent_question_id: string | null;
  client_position_id: string | null;
  client_position: IQaClientPosition | null;
  decision_text: string | null;
  decision_by: string | null;
  decision_by_name: string | null;
  decision_at: string | null;
  acknowledged: boolean;
  accounted_in_calc: boolean;
  accounted_at: string | null;
  accounted_by: string | null;
  accounted_note: string | null;
  return_reason: string | null;
  withdraw_reason: string | null;
  closed_at: string | null;
  closed_by: string | null;
  is_legacy: boolean;
  legacy_number: string | null;
  legacy_sheet: string | null;
  needs_review: string | null;
  row_version: number;
  created_at: string;
  created_by: string | null;
  updated_at: string;
  updated_by: string | null;
}

export interface IQaLastAnswer {
  id: string;
  text: string;
  kind: string;
  version_no: number;
  /** YYYY-MM-DD */
  answer_date: string | null;
  received_at: string | null;
  confirmed_at: string;
}

export interface IQaPackageRef {
  id: string;
  number: number;
  status: string;
  form_no: number;
  /** YYYY-MM-DD */
  sent_date: string | null;
}

/** Строка списка; тот же вид у ответов create/patch/actions/versions/decision и у `current` при QA_CONFLICT. */
export interface IQaQuestionItem extends IQaQuestion {
  last_answer: IQaLastAnswer | null;
  packages: IQaPackageRef[];
  attachments_count: number;
  /** Самая ранняя дата отправки пакета со статусом sent, YYYY-MM-DD. */
  sent_date: string | null;
  /** Дата последнего ответа (answer_date, иначе дата подтверждения), YYYY-MM-DD. */
  answer_date: string | null;
}

export interface IQaQuestionVersion {
  id: string;
  version_no: number;
  text: string;
  section: string | null;
  doc_cipher: string | null;
  doc_sheet: string | null;
  basis: string | null;
  external_note: string | null;
  created_at: string;
  created_by: string | null;
  created_by_name: string | null;
}

export interface IQaAnswerSource {
  source_id: string;
  kind: string;
  file_name: string | null;
  sheet: string | null;
  locator: string;
  email_from: string | null;
  email_date: string | null;
  email_link: string | null;
  fragment: string | null;
}

export interface IQaAttachmentMeta {
  id: string;
  owner_type: QaAttachmentOwner;
  owner_id: string;
  file_name: string;
  mime: string;
  size_bytes: number;
  is_external: boolean;
  origin: string | null;
  /** true — png/jpeg/gif/webp: можно показывать картинкой. */
  inline: boolean;
  created_at: string;
  created_by: string | null;
  created_by_name: string | null;
}

export interface IQaAnswer {
  id: string;
  text: string;
  kind: string;
  version_no: number;
  supersedes_answer_id: string | null;
  answer_date: string | null;
  received_at: string | null;
  confirmed_at: string;
  confirmed_by: string | null;
  confirmed_by_name: string | null;
  package_id: string | null;
  sources: IQaAnswerSource[];
  attachments: IQaAttachmentMeta[];
}

/** Тело ручного внесения ответа заказчика (POST …/questions/{id}/answers). */
export interface IQaAnswerCreate {
  text: string;
}

export interface IQaPackageItemSnapshot {
  form_no: number;
  external_id: string;
  version_no: number;
  active: boolean;
  text_snapshot: string;
  ref_snapshot: string | null;
  basis_snapshot: string | null;
  note_snapshot: string | null;
}

export interface IQaQuestionPackage {
  id: string;
  number: number;
  public_id: string;
  status: string;
  sent_date: string | null;
  outgoing_ref: string | null;
  formed_at: string;
  items: IQaPackageItemSnapshot[];
}

export interface IQaQuestionClarification {
  id: string;
  seq: number;
  kind: QaClarificationKind;
  section: string;
  appendix: string | null;
  clause: string | null;
  exec_status: QaExecStatus;
  answer_id: string | null;
}

export interface IQaAuditEntry {
  id: number;
  action: string;
  user_id: string | null;
  user_name: string | null;
  at: string;
  details: Record<string, unknown> | null;
}

/** Карточка: поля вопроса и last_answer/attachments_count те же, что в списке; packages — подробные. */
export interface IQaQuestionCard extends IQaQuestion {
  last_answer: IQaLastAnswer | null;
  sent_date: string | null;
  answer_date: string | null;
  attachments_count: number;
  versions: IQaQuestionVersion[];
  answers: IQaAnswer[];
  packages: IQaQuestionPackage[];
  clarifications: IQaQuestionClarification[];
  attachments: IQaAttachmentMeta[];
  audit: IQaAuditEntry[];
}

export interface IQaClarificationLink {
  id: string;
  question_id: string;
  question_seq: number;
  answer_id: string | null;
}

export interface IQaClarification {
  id: string;
  tender_number: string;
  seq: number;
  kind: QaClarificationKind;
  section: string;
  appendix: string | null;
  clause: string | null;
  original_text: string | null;
  proposed_text: string | null;
  rationale: string | null;
  required_text: string | null;
  document_ref: string | null;
  responsible_id: string | null;
  responsible_name: string | null;
  exec_status: QaExecStatus;
  note: string | null;
  pricing_note: string | null;
  legend: string | null;
  is_legacy: boolean;
  legacy_number: string | null;
  legacy_sheet: string | null;
  needs_review: string | null;
  row_version: number;
  created_at: string;
  created_by: string | null;
  updated_at: string;
  updated_by: string | null;
  links: IQaClarificationLink[];
}

/** Фильтры списка вопросов (на сервере; статусы — через запятую). */
export interface IQaQuestionFilter {
  status?: QaQuestionStatus[];
  section?: string;
  responsible_id?: string;
  package_id?: string;
  direction?: QaDirection;
  q?: string;
}

export interface IQaClarificationFilter {
  kind?: QaClarificationKind;
  exec_status?: QaExecStatus;
  q?: string;
}

/** Поля вопроса, которые принимают create/patch (null/'' очищает поле). */
export interface IQaQuestionFields {
  text: string;
  responsible_id: string | null;
  section: string | null;
  doc_cipher: string | null;
  doc_sheet: string | null;
  basis: string | null;
  doc_link: string | null;
  external_note: string | null;
  internal_note: string | null;
  parent_question_id: string | null;
  client_position_id: string | null;
}

export interface IQaQuestionCreate extends Partial<IQaQuestionFields> {
  text: string;
  direction?: QaDirection;
  /** true — сразу «На проверку». */
  submit?: boolean;
}

export interface IQaQuestionVersionCreate {
  text: string;
  section?: string | null;
  doc_cipher?: string | null;
  doc_sheet?: string | null;
  basis?: string | null;
  external_note?: string | null;
}

export interface IQaDecisionPatch {
  decision_text?: string | null;
  acknowledged?: boolean;
  accounted_in_calc?: boolean;
  accounted_note?: string | null;
}

/** Поля уточнения для create/patch. */
export interface IQaClarificationFields {
  kind: QaClarificationKind;
  section: string;
  appendix: string | null;
  clause: string | null;
  original_text: string | null;
  proposed_text: string | null;
  rationale: string | null;
  required_text: string | null;
  document_ref: string | null;
  responsible_id: string | null;
  exec_status: QaExecStatus;
  note: string | null;
  pricing_note: string | null;
  legend: string | null;
}

export interface IQaClarificationLinkInput {
  question_id: string;
  answer_id?: string | null;
}

export interface IQaQuestionFromClarification {
  question: IQaQuestionItem;
  clarification: IQaClarification;
}

/** Разобранная ошибка API раздела: HTTP-статус, код домена (QA_*) и сообщение сервера. */
export interface IQaErrorInfo {
  status: number | null;
  code: string | null;
  message: string;
}
