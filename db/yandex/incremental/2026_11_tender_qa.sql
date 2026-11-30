-- =============================================================================
-- 2026_11_tender_qa.sql — «Вопросы и уточнения» по тендеру.
--
-- SCOPE: таблицы tender_qa_* (вопросы и их версии, пакеты для заказчика и их
-- строки, источники и черновики импорта ответов, подтверждённые ответы,
-- уточнения по ТЗ и связи, вложения, журнал).
--
-- КЛЮЧ: все записи привязаны к ТЕНДЕРУ БЕЗ ВЕРСИИ — tender_number text (btrim),
-- без FK на tenders и без каскада: вопросы идут сквозь весь тендер, удаление любой
-- версии расчёта их не трогает; раздел работает и для записи перечня без расчёта.
-- Допустимость номера (есть в tender_registry или tenders) проверяет приложение.
-- client_position_id — FK на client_positions (SET NULL); принадлежность позиции
-- любой версии tenders с этим номером проверяет приложение.
--
-- НОМЕРА (questions.seq, clarifications.seq, packages.number): приложение берёт
-- max+1 под pg_advisory_xact_lock(hashtext('tender_qa:' || tender_number)).
-- ОПТИМИСТИЧНАЯ БЛОКИРОВКА: row_version у questions, clarifications, packages, sources.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql. GRANT не нужны (см. 08_permissions.sql).
--
-- ИДЕМПОТЕНТНО И ПЕРЕЗАПУСКАЕМО: CREATE TABLE/INDEX IF NOT EXISTS.
--
-- ПОРЯДОК ВЫКАТКИ: миграция → бэкенд → фронтенд.
-- Применяется к production только после явного подтверждения пользователя.
-- =============================================================================

BEGIN;

-- tender_qa_questions
CREATE TABLE IF NOT EXISTS public.tender_qa_questions (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    seq integer NOT NULL,
    direction text NOT NULL DEFAULT 'outgoing',
    status text NOT NULL DEFAULT 'draft',
    current_version integer NOT NULL DEFAULT 1,
    author_id uuid,
    responsible_id uuid,
    responsible_name text,
    section text,
    doc_cipher text,
    doc_sheet text,
    basis text,
    doc_link text,
    external_note text,
    internal_note text,
    parent_question_id uuid,
    client_position_id uuid,
    decision_text text,
    decision_by uuid,
    decision_at timestamp with time zone,
    acknowledged boolean NOT NULL DEFAULT false,
    accounted_in_calc boolean NOT NULL DEFAULT false,
    accounted_at timestamp with time zone,
    accounted_by uuid,
    accounted_note text,
    return_reason text,
    withdraw_reason text,
    closed_at timestamp with time zone,
    closed_by uuid,
    is_legacy boolean NOT NULL DEFAULT false,
    legacy_key text,
    legacy_hash text,
    legacy_number text,
    legacy_sheet text,
    needs_review text,
    row_version integer NOT NULL DEFAULT 1,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_by uuid,
    CONSTRAINT tender_qa_questions_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_questions_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_questions_tender_seq_key UNIQUE (tender_number, seq),
    CONSTRAINT tender_qa_questions_tender_legacy_key_key UNIQUE (tender_number, legacy_key),
    CONSTRAINT tender_qa_questions_direction_check CHECK (direction IN ('outgoing', 'incoming')),
    CONSTRAINT tender_qa_questions_status_check CHECK (status IN ('draft', 'review', 'ready', 'sent', 'partial', 'answered', 'closed', 'withdrawn')),
    CONSTRAINT tender_qa_questions_parent_question_id_fkey FOREIGN KEY (parent_question_id) REFERENCES public.tender_qa_questions(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_client_position_id_fkey FOREIGN KEY (client_position_id) REFERENCES public.client_positions(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_responsible_id_fkey FOREIGN KEY (responsible_id) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_decision_by_fkey FOREIGN KEY (decision_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_accounted_by_fkey FOREIGN KEY (accounted_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_closed_by_fkey FOREIGN KEY (closed_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_questions_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_questions IS 'Вопросы и уточнения: вопрос по тендеру (ключ — tender_number, без версии расчёта)';
COMMENT ON COLUMN public.tender_qa_questions.tender_number IS 'Номер тендера (btrim); без FK — вопросы не зависят от версий расчёта';
COMMENT ON COLUMN public.tender_qa_questions.seq IS 'Внутренний номер В-N в тендере';
COMMENT ON COLUMN public.tender_qa_questions.direction IS 'outgoing — вопрос СУ-10 заказчику; incoming — вопрос заказчика';
COMMENT ON COLUMN public.tender_qa_questions.external_note IS 'Пояснение для заказчика (в Excel только при явном выборе)';
COMMENT ON COLUMN public.tender_qa_questions.internal_note IS 'Внутренняя заметка (наружу не уходит)';
COMMENT ON COLUMN public.tender_qa_questions.client_position_id IS 'Позиция заказчика любой версии с тем же tender_number';
COMMENT ON COLUMN public.tender_qa_questions.row_version IS 'Оптимистичная блокировка';
COMMENT ON COLUMN public.tender_qa_questions.legacy_key IS 'Ключ переноса из Google Таблиц';
COMMENT ON COLUMN public.tender_qa_questions.needs_review IS 'Причина сверки при переносе';
CREATE INDEX IF NOT EXISTS idx_tender_qa_questions_tender_status
    ON public.tender_qa_questions (tender_number, status);
CREATE INDEX IF NOT EXISTS idx_tender_qa_questions_responsible
    ON public.tender_qa_questions (tender_number, responsible_id);
CREATE INDEX IF NOT EXISTS idx_tender_qa_questions_parent
    ON public.tender_qa_questions (parent_question_id);

-- tender_qa_question_versions
CREATE TABLE IF NOT EXISTS public.tender_qa_question_versions (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    question_id uuid NOT NULL,
    version_no integer NOT NULL,
    text text NOT NULL,
    section text,
    doc_cipher text,
    doc_sheet text,
    basis text,
    external_note text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    CONSTRAINT tender_qa_question_versions_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_question_versions_question_id_fkey FOREIGN KEY (question_id) REFERENCES public.tender_qa_questions(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_question_versions_question_version_key UNIQUE (question_id, version_no),
    CONSTRAINT tender_qa_question_versions_text_check CHECK (btrim(text) <> ''),
    CONSTRAINT tender_qa_question_versions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_question_versions IS 'Версии текста вопроса (снимок внешних полей)';

-- tender_qa_packages
CREATE TABLE IF NOT EXISTS public.tender_qa_packages (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    number integer NOT NULL,
    public_id text NOT NULL,
    status text NOT NULL DEFAULT 'formed',
    is_legacy boolean NOT NULL DEFAULT false,
    legacy_key text,
    template_version text NOT NULL,
    include_notes boolean NOT NULL DEFAULT false,
    include_attachments boolean NOT NULL DEFAULT false,
    file_content bytea,
    file_name text,
    file_sha256 text,
    formed_at timestamp with time zone NOT NULL DEFAULT now(),
    formed_by uuid,
    sent_at timestamp with time zone,
    sent_by uuid,
    sent_date date,
    outgoing_ref text,
    cancelled_at timestamp with time zone,
    cancelled_by uuid,
    cancel_reason text,
    row_version integer NOT NULL DEFAULT 1,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT tender_qa_packages_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_packages_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_packages_tender_number_key UNIQUE (tender_number, number),
    CONSTRAINT tender_qa_packages_public_id_key UNIQUE (public_id),
    CONSTRAINT tender_qa_packages_tender_legacy_key_key UNIQUE (tender_number, legacy_key),
    CONSTRAINT tender_qa_packages_status_check CHECK (status IN ('formed', 'sent', 'cancelled')),
    CONSTRAINT tender_qa_packages_template_version_check CHECK (template_version IN ('base-v1', 'legacy')),
    CONSTRAINT tender_qa_packages_formed_by_fkey FOREIGN KEY (formed_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_packages_sent_by_fkey FOREIGN KEY (sent_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_packages_cancelled_by_fkey FOREIGN KEY (cancelled_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_packages IS 'Пакеты вопросов, сформированные для заказчика (Excel хранится в БД)';
COMMENT ON COLUMN public.tender_qa_packages.public_id IS 'Публичный ID пакета вида TH-P-XXXXXXXX';
COMMENT ON COLUMN public.tender_qa_packages.sent_at IS 'Момент подтверждения отправки';
COMMENT ON COLUMN public.tender_qa_packages.sent_date IS 'Дата исходящего письма';

-- tender_qa_package_items
CREATE TABLE IF NOT EXISTS public.tender_qa_package_items (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    package_id uuid NOT NULL,
    question_id uuid NOT NULL,
    question_version_id uuid NOT NULL,
    form_no integer NOT NULL,
    external_id text NOT NULL,
    text_snapshot text NOT NULL,
    ref_snapshot text,
    basis_snapshot text,
    note_snapshot text,
    active boolean NOT NULL DEFAULT true,
    CONSTRAINT tender_qa_package_items_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_package_items_package_id_fkey FOREIGN KEY (package_id) REFERENCES public.tender_qa_packages(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_package_items_question_id_fkey FOREIGN KEY (question_id) REFERENCES public.tender_qa_questions(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_package_items_question_version_id_fkey FOREIGN KEY (question_version_id) REFERENCES public.tender_qa_question_versions(id) ON DELETE NO ACTION,
    CONSTRAINT tender_qa_package_items_package_form_no_key UNIQUE (package_id, form_no),
    CONSTRAINT tender_qa_package_items_package_question_key UNIQUE (package_id, question_id),
    CONSTRAINT tender_qa_package_items_external_id_key UNIQUE (external_id)
);
COMMENT ON TABLE public.tender_qa_package_items IS 'Строки пакета: снимок текста вопроса на момент формирования';
COMMENT ON COLUMN public.tender_qa_package_items.external_id IS 'ID строки вида TH-XXXXXXXX (в форме для заказчика)';
COMMENT ON COLUMN public.tender_qa_package_items.active IS 'false после отмены пакета';
CREATE INDEX IF NOT EXISTS idx_tender_qa_package_items_question
    ON public.tender_qa_package_items (question_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_tender_qa_package_items_live_version
    ON public.tender_qa_package_items (question_version_id) WHERE active;

-- tender_qa_answers
CREATE TABLE IF NOT EXISTS public.tender_qa_answers (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    text text NOT NULL,
    text_hash text NOT NULL,
    kind text NOT NULL DEFAULT 'full',
    answer_date date,
    received_at timestamp with time zone,
    confirmed_at timestamp with time zone NOT NULL,
    confirmed_by uuid,
    package_id uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT tender_qa_answers_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_answers_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_answers_kind_check CHECK (kind IN ('full', 'partial')),
    CONSTRAINT tender_qa_answers_package_id_fkey FOREIGN KEY (package_id) REFERENCES public.tender_qa_packages(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_answers_confirmed_by_fkey FOREIGN KEY (confirmed_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_answers IS 'Подтверждённые официальные ответы заказчика';
COMMENT ON COLUMN public.tender_qa_answers.text_hash IS 'sha256 нормализованного текста';
CREATE INDEX IF NOT EXISTS idx_tender_qa_answers_tender
    ON public.tender_qa_answers (tender_number);

-- tender_qa_sources
CREATE TABLE IF NOT EXISTS public.tender_qa_sources (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    file_content bytea,
    file_name text,
    file_sha256 text,
    sheet_name text,
    header_row integer,
    column_map jsonb,
    package_id uuid,
    email_from text,
    email_subject text,
    email_date timestamp with time zone,
    received_at timestamp with time zone,
    email_message_id text,
    email_link text,
    email_text text,
    content_sha256 text NOT NULL,
    parsed jsonb,
    row_version integer NOT NULL DEFAULT 1,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    CONSTRAINT tender_qa_sources_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_sources_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_sources_kind_check CHECK (kind IN ('xlsx', 'email', 'legacy_qa', 'legacy_tz')),
    CONSTRAINT tender_qa_sources_status_check CHECK (status IN ('draft', 'confirmed')),
    CONSTRAINT tender_qa_sources_package_id_fkey FOREIGN KEY (package_id) REFERENCES public.tender_qa_packages(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_sources_tender_kind_sha_key UNIQUE (tender_number, kind, content_sha256),
    CONSTRAINT tender_qa_sources_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_sources IS 'Источники ответов и переноса: Excel, письмо, выгрузка Google Таблиц';
COMMENT ON COLUMN public.tender_qa_sources.content_sha256 IS 'xlsx — sha файла; email — sha(норм. текст|from|date); legacy — sha файла';

-- tender_qa_import_rows
CREATE TABLE IF NOT EXISTS public.tender_qa_import_rows (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    source_id uuid NOT NULL,
    locator text NOT NULL,
    raw jsonb,
    form_no integer,
    external_id text,
    question_text text,
    ref_text text,
    answer_text text,
    package_id uuid,
    proposed_question_ids uuid[] NOT NULL DEFAULT '{}',
    candidates jsonb,
    match_result text,
    match_reason text,
    decision text NOT NULL DEFAULT 'pending',
    answer_kind text NOT NULL DEFAULT 'full',
    binding_confirmed boolean NOT NULL DEFAULT false,
    merge_into_answer_id uuid,
    confirmed_answer_id uuid,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT tender_qa_import_rows_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_import_rows_source_id_fkey FOREIGN KEY (source_id) REFERENCES public.tender_qa_sources(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_import_rows_source_locator_key UNIQUE (source_id, locator),
    CONSTRAINT tender_qa_import_rows_match_result_check CHECK (match_result IN ('exact', 'review', 'duplicate', 'error', 'empty')),
    CONSTRAINT tender_qa_import_rows_decision_check CHECK (decision IN ('pending', 'deferred', 'skipped', 'confirmed')),
    CONSTRAINT tender_qa_import_rows_answer_kind_check CHECK (answer_kind IN ('full', 'partial')),
    CONSTRAINT tender_qa_import_rows_package_id_fkey FOREIGN KEY (package_id) REFERENCES public.tender_qa_packages(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_import_rows_merge_into_answer_id_fkey FOREIGN KEY (merge_into_answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_import_rows_confirmed_answer_id_fkey FOREIGN KEY (confirmed_answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_import_rows IS 'Черновики строк предпросмотра импорта ответов';
COMMENT ON COLUMN public.tender_qa_import_rows.binding_confirmed IS 'true автоматически только для exact; для остальных — после PATCH координатора';

-- tender_qa_answer_questions
CREATE TABLE IF NOT EXISTS public.tender_qa_answer_questions (
    answer_id uuid NOT NULL,
    question_id uuid NOT NULL,
    version_no integer NOT NULL,
    supersedes_answer_id uuid,
    CONSTRAINT tender_qa_answer_questions_pkey PRIMARY KEY (answer_id, question_id),
    CONSTRAINT tender_qa_answer_questions_answer_id_fkey FOREIGN KEY (answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_answer_questions_question_id_fkey FOREIGN KEY (question_id) REFERENCES public.tender_qa_questions(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_answer_questions_supersedes_answer_id_fkey FOREIGN KEY (supersedes_answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_answer_questions_question_version_key UNIQUE (question_id, version_no)
);
COMMENT ON TABLE public.tender_qa_answer_questions IS 'Связь ответ—вопрос; версия ответа считается по вопросу';

-- tender_qa_answer_sources
CREATE TABLE IF NOT EXISTS public.tender_qa_answer_sources (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    answer_id uuid NOT NULL,
    source_id uuid NOT NULL,
    locator text NOT NULL DEFAULT '',
    fragment text,
    CONSTRAINT tender_qa_answer_sources_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_answer_sources_answer_id_fkey FOREIGN KEY (answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_answer_sources_source_id_fkey FOREIGN KEY (source_id) REFERENCES public.tender_qa_sources(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_answer_sources_answer_source_locator_key UNIQUE (answer_id, source_id, locator)
);
COMMENT ON TABLE public.tender_qa_answer_sources IS 'Источники ответа (письмо, вложение, лист Excel)';

-- tender_qa_clarifications
CREATE TABLE IF NOT EXISTS public.tender_qa_clarifications (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    seq integer NOT NULL,
    kind text NOT NULL,
    section text NOT NULL,
    appendix text,
    clause text,
    original_text text,
    proposed_text text,
    rationale text,
    required_text text,
    document_ref text,
    responsible_id uuid,
    responsible_name text,
    exec_status text NOT NULL DEFAULT 'open',
    note text,
    pricing_note text,
    legend text,
    is_legacy boolean NOT NULL DEFAULT false,
    legacy_key text,
    legacy_hash text,
    legacy_sheet text,
    legacy_number text,
    needs_review text,
    row_version integer NOT NULL DEFAULT 1,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_by uuid,
    CONSTRAINT tender_qa_clarifications_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_clarifications_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_clarifications_tender_seq_key UNIQUE (tender_number, seq),
    CONSTRAINT tender_qa_clarifications_tender_legacy_key_key UNIQUE (tender_number, legacy_key),
    CONSTRAINT tender_qa_clarifications_kind_check CHECK (kind IN ('tz_edit', 'calc_check')),
    CONSTRAINT tender_qa_clarifications_exec_status_check CHECK (exec_status IN ('open', 'in_progress', 'done', 'not_needed')),
    CONSTRAINT tender_qa_clarifications_responsible_id_fkey FOREIGN KEY (responsible_id) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_clarifications_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_clarifications_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_clarifications IS 'Уточнения по ТЗ и проверки расчёта';
COMMENT ON COLUMN public.tender_qa_clarifications.proposed_text IS 'Редакция СУ-10';
COMMENT ON COLUMN public.tender_qa_clarifications.required_text IS 'Что учесть в расчёте';

-- tender_qa_clarification_links
CREATE TABLE IF NOT EXISTS public.tender_qa_clarification_links (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    clarification_id uuid NOT NULL,
    question_id uuid NOT NULL,
    answer_id uuid,
    CONSTRAINT tender_qa_clarification_links_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_clarification_links_clarification_id_fkey FOREIGN KEY (clarification_id) REFERENCES public.tender_qa_clarifications(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_clarification_links_question_id_fkey FOREIGN KEY (question_id) REFERENCES public.tender_qa_questions(id) ON DELETE CASCADE,
    CONSTRAINT tender_qa_clarification_links_answer_id_fkey FOREIGN KEY (answer_id) REFERENCES public.tender_qa_answers(id) ON DELETE SET NULL,
    CONSTRAINT tender_qa_clarification_links_clarification_question_key UNIQUE (clarification_id, question_id)
);
COMMENT ON TABLE public.tender_qa_clarification_links IS 'Связь уточнения с вопросом (и ответом)';
CREATE INDEX IF NOT EXISTS idx_tender_qa_clarification_links_question
    ON public.tender_qa_clarification_links (question_id);

-- tender_qa_attachments
CREATE TABLE IF NOT EXISTS public.tender_qa_attachments (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    owner_type text NOT NULL,
    owner_id uuid NOT NULL,
    file_name text NOT NULL,
    mime text NOT NULL,
    size_bytes integer NOT NULL,
    sha256 text NOT NULL,
    content bytea NOT NULL,
    is_external boolean NOT NULL DEFAULT false,
    origin text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    CONSTRAINT tender_qa_attachments_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_attachments_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_attachments_owner_type_check CHECK (owner_type IN ('question', 'answer', 'clarification', 'import_row')),
    CONSTRAINT tender_qa_attachments_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_attachments IS 'Вложения (байты в БД) к вопросам, ответам, уточнениям и строкам импорта';
COMMENT ON COLUMN public.tender_qa_attachments.owner_id IS 'id владельца; FK нет (полиморфная связь), проверяется приложением';
COMMENT ON COLUMN public.tender_qa_attachments.is_external IS 'Можно показывать заказчику (в форме)';
COMMENT ON COLUMN public.tender_qa_attachments.origin IS '''upload'' или ''xlsx:Лист!F36''';
CREATE INDEX IF NOT EXISTS idx_tender_qa_attachments_owner
    ON public.tender_qa_attachments (owner_type, owner_id);
CREATE INDEX IF NOT EXISTS idx_tender_qa_attachments_tender
    ON public.tender_qa_attachments (tender_number);

-- tender_qa_audit
CREATE TABLE IF NOT EXISTS public.tender_qa_audit (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    tender_number text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid,
    action text NOT NULL,
    user_id uuid,
    at timestamp with time zone NOT NULL DEFAULT now(),
    details jsonb,
    CONSTRAINT tender_qa_audit_pkey PRIMARY KEY (id),
    CONSTRAINT tender_qa_audit_tender_number_check CHECK (btrim(tender_number) <> ''),
    CONSTRAINT tender_qa_audit_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL
);
COMMENT ON TABLE public.tender_qa_audit IS 'Журнал действий по вопросам и уточнениям';
CREATE INDEX IF NOT EXISTS idx_tender_qa_audit_entity
    ON public.tender_qa_audit (tender_number, entity_type, entity_id, at DESC);

COMMIT;
