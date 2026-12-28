-- =============================================================================
-- 03_tables.sql — application public tables (columns only).
--
-- Source: supabase/migrations/00000000000002_baseline_tables.sql.
--
-- IMPORT-FRIENDLY SPLIT:
--   * This file creates tables with columns + column defaults + NOT NULL only.
--   * PRIMARY KEY / UNIQUE / CHECK / FOREIGN KEY constraints live in
--     06_indexes_constraints.sql so a bulk PROD->Yandex data load can run
--     before constraints/indexes are validated.
--
-- CLEANING APPLIED vs the Supabase migration:
--   * DEFAULT extensions.uuid_generate_v4()  ->  DEFAULT gen_random_uuid()
--     (no schema-qualified extension calls; gen_random_uuid() is from pgcrypto,
--      already enabled on the Yandex cluster — see 07_SCHEMA_BUILD_REPORT.md §10).
--   * No CREATE EXTENSION. No Supabase-internal objects.
--
-- 40 tables. Order = original migration levels (independent -> dependent), kept
-- for readability only (no FKs here, so order is not load-critical).
-- =============================================================================

-- ----- LEVEL 0: independent tables -----------------------------------------

CREATE TABLE IF NOT EXISTS public.roles (
    code text NOT NULL,
    name text NOT NULL,
    allowed_pages jsonb NOT NULL DEFAULT '[]'::jsonb,
    is_system_role boolean NOT NULL DEFAULT false,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    color text DEFAULT 'default'::text
);

CREATE TABLE IF NOT EXISTS public.units (
    code text NOT NULL,
    name text NOT NULL,
    description text,
    category text,
    sort_order integer DEFAULT 0,
    is_active boolean DEFAULT true,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.construction_scopes (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.tender_statuses (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.markup_parameters (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    key text NOT NULL,
    label text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    order_num integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    default_value numeric NOT NULL DEFAULT 0,
    percent_set text NOT NULL DEFAULT 'old'
);

CREATE TABLE IF NOT EXISTS public.library_folders (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    type text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    parent_id uuid
);

CREATE TABLE IF NOT EXISTS public.notifications (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    type text NOT NULL,
    title text NOT NULL,
    message text NOT NULL,
    related_entity_type text,
    related_entity_id uuid,
    is_read boolean NOT NULL DEFAULT false,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

-- ----- LEVEL 1 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.users (
    id uuid NOT NULL,
    full_name text NOT NULL,
    email text NOT NULL,
    access_status public.access_status_type NOT NULL DEFAULT 'pending'::public.access_status_type,
    approved_by uuid,
    approved_at timestamp with time zone,
    registration_date timestamp with time zone NOT NULL DEFAULT now(),
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    access_enabled boolean DEFAULT true,
    role_code text NOT NULL,
    allowed_pages jsonb DEFAULT '[]'::jsonb,
    tender_deadline_extensions jsonb DEFAULT '[]'::jsonb,
    current_work_mode public.work_mode DEFAULT 'office'::public.work_mode,
    current_work_status public.work_status DEFAULT 'working'::public.work_status
);

CREATE TABLE IF NOT EXISTS public.cost_categories (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    unit text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.material_names (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    unit text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.work_names (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    unit text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

-- ----- LEVEL 2 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.tenders (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    title text NOT NULL,
    description text,
    client_name text NOT NULL,
    tender_number text NOT NULL,
    submission_deadline timestamp with time zone,
    version integer DEFAULT 1,
    area_client numeric,
    area_sp numeric,
    usd_rate numeric,
    eur_rate numeric,
    cny_rate numeric,
    upload_folder text,
    bsm_link text,
    tz_link text,
    qa_form_link text,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    created_by uuid,
    markup_tactic_id uuid,
    apply_subcontract_works_growth boolean DEFAULT true,
    apply_subcontract_materials_growth boolean DEFAULT true,
    housing_class public.housing_class_type,
    construction_scope public.construction_scope_type,
    project_folder_link text,
    is_archived boolean NOT NULL DEFAULT false,
    volume_title text DEFAULT 'Полный объём строительства'::text,
    cached_grand_total numeric NOT NULL DEFAULT 0,
    -- SUM(boq_items.total_amount); пишет только Go helper RecalculateTenderGrandTotalTx
    cached_base_total numeric NOT NULL DEFAULT 0,
    financial_approved boolean NOT NULL DEFAULT false,
    financial_approved_by uuid,
    financial_approved_at timestamp with time zone,
    -- 0-F2: минимальная revision-модель финансового расчёта
    financial_input_revision bigint NOT NULL DEFAULT 0,
    financial_calculation_revision bigint NOT NULL DEFAULT 0,
    financial_calculation_status text NOT NULL DEFAULT 'calculated'
        CONSTRAINT tenders_financial_calculation_status_check
        CHECK (financial_calculation_status IN ('calculated', 'stale', 'calculating', 'failed')),
    financial_calculation_started_at timestamp with time zone,
    financial_calculated_at timestamp with time zone,
    financial_calculation_error_code text,
    financial_calculation_error_message text,
    CONSTRAINT tenders_financial_revision_order_check
        CHECK (financial_calculation_revision <= financial_input_revision)
);

CREATE TABLE IF NOT EXISTS public.detail_cost_categories (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    cost_category_id uuid NOT NULL,
    location text NOT NULL,
    name text NOT NULL,
    unit text NOT NULL,
    order_num integer DEFAULT 0,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.markup_tactics (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text,
    sequences jsonb NOT NULL DEFAULT '{"мат": [], "раб": [], "суб-мат": [], "суб-раб": [], "мат-комп.": [], "раб-комп.": []}'::jsonb,
    base_costs jsonb NOT NULL DEFAULT '{"мат": 0, "раб": 0, "суб-мат": 0, "суб-раб": 0, "мат-комп.": 0, "раб-комп.": 0}'::jsonb,
    user_id uuid,
    is_global boolean DEFAULT false,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.materials_library (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    material_type public.material_type NOT NULL,
    item_type public.boq_item_type NOT NULL,
    consumption_coefficient numeric DEFAULT 1.0000,
    unit_rate numeric NOT NULL,
    currency_type public.currency_type NOT NULL DEFAULT 'RUB'::public.currency_type,
    delivery_price_type public.delivery_price_type NOT NULL DEFAULT 'в цене'::public.delivery_price_type,
    delivery_amount numeric DEFAULT 0.00000,
    material_name_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    folder_id uuid
);

CREATE TABLE IF NOT EXISTS public.works_library (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    work_name_id uuid NOT NULL,
    item_type public.boq_item_type NOT NULL,
    unit_rate numeric NOT NULL,
    currency_type public.currency_type NOT NULL DEFAULT 'RUB'::public.currency_type,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    folder_id uuid
);

-- ----- LEVEL 3 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.tender_registry (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    title text NOT NULL,
    client_name text NOT NULL,
    construction_scope_id uuid,
    area numeric,
    submission_date timestamp with time zone,
    construction_start_date timestamp with time zone,
    site_visit_photo_url text,
    site_visit_date timestamp with time zone,
    has_tender_package text,
    invitation_date timestamp with time zone,
    status_id uuid,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    created_by uuid,
    chronology text,
    sort_order integer NOT NULL,
    object_address text,
    tender_number text,
    is_archived boolean NOT NULL DEFAULT false,
    chronology_items jsonb DEFAULT '[]'::jsonb,
    tender_package_items jsonb DEFAULT '[]'::jsonb,
    manual_total_cost numeric,
    object_coordinates text,
    commission_date timestamp with time zone,
    dashboard_status text DEFAULT 'calc'::text
);

CREATE TABLE IF NOT EXISTS public.client_positions (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    position_number numeric NOT NULL,
    unit_code text,
    volume numeric,
    client_note text,
    item_no text,
    work_name text NOT NULL,
    manual_volume numeric,
    manual_note text,
    hierarchy_level integer DEFAULT 0,
    is_additional boolean DEFAULT false,
    -- 0-F2 baseline gap found by the disposable-DB acceptance run: these two
    -- columns exist in production and are read by the prepared-redistribution
    -- pipeline (loadPreparedPositions), but were missing from the baseline.
    section_number text,
    position_name text,
    parent_position_id uuid,
    total_material numeric DEFAULT 0,
    total_works numeric DEFAULT 0,
    material_cost_per_unit numeric DEFAULT 0,
    work_cost_per_unit numeric DEFAULT 0,
    total_commercial_material numeric DEFAULT 0,
    total_commercial_work numeric DEFAULT 0,
    total_commercial_material_per_unit numeric DEFAULT 0,
    total_commercial_work_per_unit numeric DEFAULT 0,
    rich_runs jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.import_sessions (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid,
    tender_id uuid,
    file_name text,
    items_count integer NOT NULL DEFAULT 0,
    positions_snapshot jsonb,
    imported_at timestamp with time zone NOT NULL DEFAULT now(),
    cancelled_at timestamp with time zone,
    cancelled_by uuid,
    created_positions jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS public.templates (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    detail_cost_category_id uuid NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    folder_id uuid
);

CREATE TABLE IF NOT EXISTS public.construction_cost_volumes (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    detail_cost_category_id uuid,
    volume numeric DEFAULT 0,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    group_key text,
    notes text
);

CREATE TABLE IF NOT EXISTS public.tender_insurance (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    judicial_pct numeric NOT NULL DEFAULT 0,
    total_pct numeric NOT NULL DEFAULT 0,
    apt_price_m2 numeric NOT NULL DEFAULT 0,
    apt_area numeric NOT NULL DEFAULT 0,
    parking_price_m2 numeric NOT NULL DEFAULT 0,
    parking_area numeric NOT NULL DEFAULT 0,
    storage_price_m2 numeric NOT NULL DEFAULT 0,
    storage_area numeric NOT NULL DEFAULT 0,
    distribute_to_rows boolean NOT NULL DEFAULT true,
    zos_amount numeric NOT NULL DEFAULT 0,
    zos_distribute_to_rows boolean NOT NULL DEFAULT true,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tender_insurance_zos_amount_nonneg CHECK (zos_amount >= 0)
);

CREATE TABLE IF NOT EXISTS public.tender_markup_percentage (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    markup_parameter_id uuid NOT NULL,
    value numeric NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.tender_notes (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    user_id uuid NOT NULL,
    note_text text NOT NULL DEFAULT ''::text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.tender_pricing_distribution (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    markup_tactic_id uuid,
    basic_material_base_target text NOT NULL DEFAULT 'material'::text,
    basic_material_markup_target text NOT NULL DEFAULT 'work'::text,
    auxiliary_material_base_target text NOT NULL DEFAULT 'work'::text,
    auxiliary_material_markup_target text NOT NULL DEFAULT 'work'::text,
    work_base_target text NOT NULL DEFAULT 'work'::text,
    work_markup_target text NOT NULL DEFAULT 'work'::text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    subcontract_basic_material_base_target text NOT NULL DEFAULT 'work'::text,
    subcontract_basic_material_markup_target text NOT NULL DEFAULT 'work'::text,
    subcontract_auxiliary_material_base_target text NOT NULL DEFAULT 'work'::text,
    subcontract_auxiliary_material_markup_target text NOT NULL DEFAULT 'work'::text,
    component_material_base_target text NOT NULL DEFAULT 'work'::text,
    component_material_markup_target text NOT NULL DEFAULT 'work'::text,
    component_work_base_target text NOT NULL DEFAULT 'work'::text,
    component_work_markup_target text NOT NULL DEFAULT 'work'::text
);

CREATE TABLE IF NOT EXISTS public.tender_documents (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    section_type varchar NOT NULL,
    title varchar NOT NULL,
    original_filename varchar,
    content_markdown text NOT NULL,
    file_size bigint,
    upload_date timestamp with time zone DEFAULT now(),
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.subcontract_growth_exclusions (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    detail_cost_category_id uuid NOT NULL,
    exclusion_type text NOT NULL DEFAULT 'works'::text,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.user_tasks (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    tender_id uuid,
    description text NOT NULL,
    task_status public.task_status DEFAULT 'running'::public.task_status,
    completed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now()
);

-- ----- LEVEL 4 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.boq_items (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    client_position_id uuid NOT NULL,
    sort_number integer NOT NULL DEFAULT 0,
    boq_item_type public.boq_item_type NOT NULL,
    material_type public.material_type,
    material_name_id uuid,
    work_name_id uuid,
    unit_code text,
    quantity numeric,
    base_quantity numeric,
    consumption_coefficient numeric,
    conversion_coefficient numeric,
    delivery_price_type public.delivery_price_type,
    delivery_amount numeric DEFAULT 0.00000,
    currency_type public.currency_type DEFAULT 'RUB'::public.currency_type,
    total_amount numeric,
    detail_cost_category_id uuid,
    quote_link text,
    -- 1.3: справочные даты источника цены (metadata-only, вне расчёта)
    quote_price_date date,
    quote_valid_until date,
    CONSTRAINT boq_items_quote_dates_check
        CHECK (quote_valid_until IS NULL OR quote_price_date IS NULL
            OR quote_valid_until >= quote_price_date),
    commercial_markup numeric,
    total_commercial_material_cost numeric,
    total_commercial_work_cost numeric,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    parent_work_item_id uuid,
    description text,
    unit_rate numeric DEFAULT 0.00,
    import_session_id uuid
);

CREATE TABLE IF NOT EXISTS public.boq_items_audit (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    boq_item_id uuid NOT NULL,
    operation_type text NOT NULL,
    changed_at timestamp with time zone NOT NULL DEFAULT now(),
    changed_by uuid,
    old_data jsonb,
    new_data jsonb,
    changed_fields text[]
);

-- Журнал количества и примечания ГП (кто, когда, было → стало; перенос автора
-- между версиями). Инкремент: 2026_10_mcp_row_authorship.sql.
CREATE TABLE IF NOT EXISTS public.client_position_gp_audit (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    client_position_id uuid NOT NULL,
    tender_id uuid NOT NULL,
    changed_by uuid,
    origin text NOT NULL DEFAULT 'edit',
    request_key text,
    old_manual_volume numeric,
    new_manual_volume numeric,
    old_manual_note text,
    new_manual_note text,
    changed_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.template_items (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    template_id uuid NOT NULL,
    kind text NOT NULL,
    work_library_id uuid,
    material_library_id uuid,
    parent_work_item_id uuid,
    conversation_coeff numeric,
    position integer NOT NULL DEFAULT 0,
    note text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    detail_cost_category_id uuid
);

CREATE TABLE IF NOT EXISTS public.user_position_filters (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    tender_id uuid NOT NULL,
    position_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.comparison_notes (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id_1 uuid NOT NULL,
    tender_id_2 uuid NOT NULL,
    cost_category_name text NOT NULL,
    detail_category_key text,
    note text NOT NULL DEFAULT ''::text,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    created_by uuid
);

CREATE TABLE IF NOT EXISTS public.cost_redistribution_results (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    markup_tactic_id uuid NOT NULL,
    boq_item_id uuid NOT NULL,
    original_work_cost numeric,
    deducted_amount numeric NOT NULL DEFAULT 0,
    added_amount numeric NOT NULL DEFAULT 0,
    final_work_cost numeric,
    redistribution_rules jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);

-- Снижение коммерческой стоимости на «Финансовых показателях».
-- Хранятся только параметры (enabled + rules); суммы пересчитываются на загрузке.
CREATE TABLE IF NOT EXISTS public.tender_fi_discounts (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    enabled boolean NOT NULL DEFAULT false,
    rules jsonb NOT NULL DEFAULT '[]'::jsonb,
    mode text NOT NULL DEFAULT 'discount',
    zeroed_position_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- ----- LEVEL 5 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.projects (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    client_name text NOT NULL,
    contract_cost numeric NOT NULL DEFAULT 0,
    area numeric,
    construction_end_date date,
    tender_id uuid,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid,
    contract_date date
);

CREATE TABLE IF NOT EXISTS public.project_additional_agreements (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    agreement_date date NOT NULL,
    amount numeric NOT NULL,
    description text,
    agreement_number text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.project_monthly_completion (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    year integer NOT NULL,
    month integer NOT NULL,
    actual_amount numeric NOT NULL DEFAULT 0,
    forecast_amount numeric,
    note text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- ----- LEVEL 6 --------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public.tender_groups (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    name text NOT NULL,
    color text NOT NULL DEFAULT '#1677ff'::text,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    quality_level smallint,
    quality_comment text,
    quality_updated_by uuid,
    quality_updated_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS public.tender_group_members (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    group_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.tender_iterations (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    group_id uuid NOT NULL,
    user_id uuid NOT NULL,
    iteration_number integer NOT NULL,
    user_comment text NOT NULL,
    user_amount numeric,
    submitted_at timestamp with time zone NOT NULL DEFAULT now(),
    manager_id uuid,
    manager_comment text,
    manager_responded_at timestamp with time zone,
    approval_status text NOT NULL DEFAULT 'pending'::text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- Этап 2.3: Smart Import Memory — персональные профили сопоставления колонок
-- и подтверждённые номенклатурные aliases (только явные решения пользователя;
-- без financial-полей, workbook bytes и AI prompt/response).
CREATE TABLE IF NOT EXISTS public.boq_import_mapping_profiles (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    normalized_header_signature text NOT NULL CHECK (length(normalized_header_signature) > 0),
    mapping_schema_version integer NOT NULL,
    normalization_version integer NOT NULL,
    mapping jsonb NOT NULL DEFAULT '{}'::jsonb,
    fixed_options jsonb NOT NULL DEFAULT '{}'::jsonb,
    sheet_name_hint text,
    header_row_hint integer,
    is_active boolean NOT NULL DEFAULT true,
    use_count integer NOT NULL DEFAULT 0,
    last_used_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.nomenclature_import_aliases (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    catalog_kind text NOT NULL CHECK (catalog_kind IN ('material', 'work')),
    material_name_id uuid,
    work_name_id uuid,
    normalized_source_text text NOT NULL CHECK (length(btrim(normalized_source_text)) > 0),
    canonical_boq_item_type text NOT NULL CHECK (length(canonical_boq_item_type) > 0),
    normalized_unit_code text,
    detail_cost_category_id uuid,
    normalization_version integer NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    use_count integer NOT NULL DEFAULT 0,
    last_used_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT nomenclature_import_aliases_kind_fk_chk CHECK (
        (catalog_kind = 'material' AND material_name_id IS NOT NULL AND work_name_id IS NULL)
        OR
        (catalog_kind = 'work' AND work_name_id IS NOT NULL AND material_name_id IS NULL)
    )
);

-- Этап 2.5: OpenRouter AI Administration — персистентные настройки AI-фичи.
-- API key OpenRouter здесь НЕ хранится (только server env); без raw
-- prompt/response, без models catalog, без Excel/BOQ и финансовых данных.
CREATE TABLE IF NOT EXISTS public.ai_feature_settings (
    feature_code text NOT NULL CHECK (length(btrim(feature_code)) > 0),
    -- proxy_llm — режим собственного OpenAI-совместимого прокси (2026_08).
    provider text NOT NULL DEFAULT 'openrouter',
    selected_model_id text,
    selected_model_name text,
    selected_model_context_length integer,
    selected_model_max_completion_tokens integer,
    selected_model_prompt_price text,
    selected_model_completion_price text,
    selected_model_expiration_date text,
    selected_model_supported_parameters jsonb NOT NULL DEFAULT '[]'::jsonb,
    prompt_version text NOT NULL DEFAULT 'nomenclature-rerank-v1',
    provider_policy_version text NOT NULL DEFAULT 'openrouter-policy-v1',
    require_zdr boolean NOT NULL DEFAULT true,
    data_collection_policy text NOT NULL DEFAULT 'deny'
        CHECK (data_collection_policy IN ('deny', 'allow')),
    require_parameters boolean NOT NULL DEFAULT true,
    allow_provider_fallbacks boolean NOT NULL DEFAULT false,
    -- Потолок 240 (а не 120): дедлайн LLM-прокси ~190 с (2026_08).
    request_timeout_seconds integer NOT NULL DEFAULT 30,
    max_output_tokens integer NOT NULL DEFAULT 2000
        CHECK (max_output_tokens BETWEEN 128 AND 32000),
    temperature numeric(3, 2) NOT NULL DEFAULT 0
        CHECK (temperature >= 0 AND temperature <= 2),
    candidate_limit integer NOT NULL DEFAULT 20
        CHECK (candidate_limit BETWEEN 1 AND 50),
    max_rows_per_request integer NOT NULL DEFAULT 200
        CHECK (max_rows_per_request BETWEEN 1 AND 200),
    max_concurrency integer NOT NULL DEFAULT 2
        CHECK (max_concurrency BETWEEN 1 AND 3),
    monthly_budget_usd numeric(10, 2)
        CHECK (monthly_budget_usd IS NULL OR monthly_budget_usd >= 0),
    model_test_status text NOT NULL DEFAULT 'required'
        CHECK (model_test_status IN ('required', 'passed', 'failed')),
    model_test_config_hash text,
    model_tested_model_id text,
    model_tested_at timestamp with time zone,
    model_test_latency_ms integer,
    model_test_input_tokens integer,
    model_test_output_tokens integer,
    model_test_estimated_cost text,
    model_test_error_code text,
    -- 2026_08 (proxy_llm): цена модели у прокси неизвестна, поэтому USD-бюджет
    -- дополняется измеримым потолком в токенах; фактическая модель ответа
    -- фиксируется отдельно, а тест протухает по возрасту.
    monthly_token_budget bigint,
    model_test_observed_model text,
    model_test_max_age_hours integer NOT NULL DEFAULT 168,
    -- Аудируемое подтверждение делегирования privacy-политики оператору прокси.
    proxy_privacy_ack_by uuid,
    proxy_privacy_ack_at timestamp with time zone,
    proxy_privacy_ack_policy_version text,
    enabled boolean NOT NULL DEFAULT false,
    needs_review_reason text,
    -- Этап 2.6: controlled rollout (off по умолчанию; general availability НЕТ).
    rollout_mode text NOT NULL DEFAULT 'off',
    rollout_config_version integer NOT NULL DEFAULT 1,
    daily_request_limit integer NOT NULL DEFAULT 20,
    daily_row_limit integer NOT NULL DEFAULT 400,
    request_max_reserved_cost numeric(14, 8) NOT NULL DEFAULT 0.05,
    circuit_failure_threshold integer NOT NULL DEFAULT 3,
    circuit_cooldown_seconds integer NOT NULL DEFAULT 300,
    reservation_timeout_seconds integer NOT NULL DEFAULT 120,
    -- feature/ai-key-ui: UI-ключ OpenRouter — ТОЛЬКО шифротекст (AES-GCM от
    -- серверного JWT-private-key); plaintext в БД запрещён.
    api_key_ciphertext bytea,
    api_key_suffix text,
    api_key_set_at timestamp with time zone,
    api_key_set_by uuid,
    pilot_started_at timestamp with time zone,
    pilot_ended_at timestamp with time zone,
    last_live_evaluation_id uuid,
    updated_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT ai_feature_settings_enabled_requires_test CHECK (
        NOT enabled OR (
            selected_model_id IS NOT NULL
            AND model_test_status = 'passed'
            AND model_test_config_hash IS NOT NULL
        )
    ),
    -- Имена/состав совпадают с 2026_07_ai_rollout_controlled.sql (schema
    -- equivalence: baseline == migration chain; DO-блок миграции увидит
    -- существующий conname и пропустит ADD CONSTRAINT).
    CONSTRAINT ai_feature_settings_api_key_suffix_chk
        CHECK (api_key_suffix IS NULL OR length(api_key_suffix) <= 8),
    CONSTRAINT ai_feature_settings_rollout_mode_chk
        CHECK (rollout_mode IN ('off', 'evaluation', 'pilot_individual', 'pilot_bulk')),
    CONSTRAINT ai_feature_settings_rollout_limits_chk CHECK (
        rollout_config_version >= 1
        AND daily_request_limit BETWEEN 1 AND 10000
        AND daily_row_limit BETWEEN 1 AND 1000000
        AND request_max_reserved_cost > 0
        AND circuit_failure_threshold BETWEEN 1 AND 100
        AND circuit_cooldown_seconds BETWEEN 10 AND 86400
        AND reservation_timeout_seconds BETWEEN 10 AND 3600
    ),
    -- Имена/состав совпадают с 2026_08_ai_proxy_llm_mode.sql.
    CONSTRAINT ai_feature_settings_provider_chk
        CHECK (provider IN ('openrouter', 'proxy_llm')),
    CONSTRAINT ai_feature_settings_request_timeout_chk
        CHECK (request_timeout_seconds BETWEEN 5 AND 240),
    -- Резервация обязана переживать вызов с ретраем (2×timeout + запас):
    -- иначе maintenance освободит её в полёте и ReconcileUsage учтёт расход дважды.
    CONSTRAINT ai_feature_settings_reservation_covers_request_chk
        CHECK (reservation_timeout_seconds >= request_timeout_seconds * 2 + 60),
    CONSTRAINT ai_feature_settings_token_budget_chk
        CHECK (monthly_token_budget IS NULL OR monthly_token_budget > 0),
    CONSTRAINT ai_feature_settings_model_test_age_chk
        CHECK (model_test_max_age_hours BETWEEN 1 AND 8760)
);

-- Этап 2.6: пилотная группа, usage ledger, feedback, circuit, evaluation.
-- В ledger/feedback НЕТ raw text/prompt/response/Excel/tender/финансовых данных.
CREATE TABLE IF NOT EXISTS public.ai_pilot_users (
    feature_code text NOT NULL,
    user_id uuid NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    daily_request_limit_override integer
        CHECK (daily_request_limit_override IS NULL OR daily_request_limit_override BETWEEN 1 AND 10000),
    daily_row_limit_override integer
        CHECK (daily_row_limit_override IS NULL OR daily_row_limit_override BETWEEN 1 AND 1000000),
    bulk_confirmation_allowed boolean NOT NULL DEFAULT false,
    expires_at timestamp with time zone,
    added_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.ai_usage_requests (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    feature_code text NOT NULL,
    user_id uuid,
    model_id text NOT NULL,
    prompt_version text NOT NULL,
    config_hash text NOT NULL,
    request_hash text NOT NULL,
    rows_count integer NOT NULL CHECK (rows_count >= 0),
    candidates_count integer NOT NULL DEFAULT 0 CHECK (candidates_count >= 0),
    reservation_amount numeric(14, 8) NOT NULL CHECK (reservation_amount >= 0),
    actual_provider_cost numeric(14, 8) CHECK (actual_provider_cost IS NULL OR actual_provider_cost >= 0),
    estimated_cost numeric(14, 8) CHECK (estimated_cost IS NULL OR estimated_cost >= 0),
    -- unpriced_reservation (2026_08): режим без каталога цен — резерв плоский,
    -- выдавать его за catalog_estimate значило бы соврать в отчётах о расходе.
    cost_source text,
    prompt_tokens integer NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
    completion_tokens integer NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
    total_tokens integer NOT NULL DEFAULT 0 CHECK (total_tokens >= 0),
    provider_outcome text,
    request_status text NOT NULL DEFAULT 'reserved'
        CHECK (request_status IN ('reserved', 'completed', 'released', 'failed')),
    reservation_underestimate boolean NOT NULL DEFAULT false,
    latency_ms integer,
    reservation_expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    completed_at timestamp with time zone,
    -- 2026_08 (proxy_llm): фактическая модель ответа ловит дрейф на стороне
    -- оператора; upstream_request_id — мост к счёту OpenRouter; reserved_tokens
    -- держит запросы «в полёте» внутри токенного потолка.
    observed_model text,
    upstream_request_id text,
    reserved_tokens bigint,
    CONSTRAINT ai_usage_requests_cost_source_chk
        CHECK (cost_source IS NULL OR cost_source IN
            ('provider_reported', 'catalog_estimate', 'unpriced_reservation'))
);

CREATE TABLE IF NOT EXISTS public.ai_row_feedback (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    request_id uuid NOT NULL,
    user_id uuid,
    row_context_hash text NOT NULL CHECK (length(row_context_hash) BETWEEN 8 AND 128),
    confidence text NOT NULL DEFAULT '',
    deterministic_top_catalog_id text,
    ai_selected_catalog_id text,
    final_selected_catalog_id text,
    outcome text CHECK (outcome IS NULL OR outcome IN ('accepted', 'changed', 'manual', 'abstained', 'unresolved')),
    selection_source text,
    imported_successfully boolean NOT NULL DEFAULT false,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    completed_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS public.ai_circuit_state (
    feature_code text NOT NULL,
    circuit_state text NOT NULL DEFAULT 'closed'
        CHECK (circuit_state IN ('closed', 'open', 'half_open')),
    consecutive_failures integer NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
    open_until timestamp with time zone,
    last_failure_code text,
    last_success_at timestamp with time zone,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.ai_evaluation_summaries (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    feature_code text NOT NULL,
    eval_mode text NOT NULL CHECK (eval_mode IN ('deterministic', 'mock', 'live')),
    dataset_kind text NOT NULL CHECK (dataset_kind IN ('synthetic', 'approved_aliases')),
    dataset_hash text NOT NULL,
    dataset_size integer NOT NULL CHECK (dataset_size >= 0),
    model_id text NOT NULL,
    prompt_version text NOT NULL,
    config_hash text NOT NULL,
    metrics jsonb NOT NULL DEFAULT '{}'::jsonb,
    gates_passed boolean NOT NULL DEFAULT false,
    gate_details jsonb NOT NULL DEFAULT '{}'::jsonb,
    executed_by uuid,
    executed_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.quality_acknowledgements (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    rule_code text NOT NULL,
    entity_id uuid NOT NULL,
    fingerprint text NOT NULL,
    verdict text NOT NULL,
    note text,
    created_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- Конвейер проверки: прогоны каталога правил и материализованное состояние находок
-- (см. db/yandex/incremental/2026_09_verification_findings.sql).
CREATE TABLE IF NOT EXISTS public.verification_runs (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    trigger_source text NOT NULL,
    input_revision bigint NOT NULL DEFAULT 0,
    catalog_hash text NOT NULL,
    rules_executed integer NOT NULL DEFAULT 0,
    rule_errors jsonb NOT NULL DEFAULT '[]'::jsonb,
    findings_total integer NOT NULL DEFAULT 0,
    opened_count integer NOT NULL DEFAULT 0,
    reopened_count integer NOT NULL DEFAULT 0,
    resolved_count integer NOT NULL DEFAULT 0,
    started_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone NOT NULL DEFAULT now(),
    duration_ms integer NOT NULL DEFAULT 0,
    triggered_by uuid
);
CREATE TABLE IF NOT EXISTS public.verification_findings (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    source text NOT NULL DEFAULT 'rules',
    rule_code text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    client_position_id uuid,
    item_id uuid,
    position_number numeric,
    item_no text,
    severity text NOT NULL,
    detail text NOT NULL,
    money_delta numeric,
    fingerprint text NOT NULL,
    first_seen_run_id uuid,
    last_seen_run_id uuid,
    first_seen_at timestamp with time zone NOT NULL DEFAULT now(),
    last_seen_at timestamp with time zone NOT NULL DEFAULT now(),
    resolved_at timestamp with time zone,
    reopen_count integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.verification_finding_events (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    finding_id uuid NOT NULL,
    event_type text NOT NULL,
    fingerprint text,
    run_id uuid,
    actor_user_id uuid,
    source text NOT NULL DEFAULT 'system',
    note text,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
-- Отметки готовности по разделам ВОР (см. 2026_09_verification_sections.sql).
CREATE TABLE IF NOT EXISTS public.verification_section_states (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    section_key text NOT NULL,
    stage text NOT NULL,
    content_hash text NOT NULL,
    hash_version smallint NOT NULL DEFAULT 1,
    note text,
    marked_by uuid,
    marked_at timestamp with time zone NOT NULL DEFAULT now(),
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.verification_section_events (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    section_key text NOT NULL,
    stage text NOT NULL,
    action text NOT NULL,
    content_hash text,
    note text,
    actor_user_id uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
-- Эталонные диапазоны удельных показателей по классу жилья
-- (см. 2026_09_benchmark_ranges.sql).
CREATE TABLE IF NOT EXISTS public.benchmark_ranges (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    metric_kind text NOT NULL,
    level text NOT NULL,
    cost_category_id uuid,
    detail_cost_category_id uuid,
    housing_class public.housing_class_type,
    construction_scope public.construction_scope_type,
    min_value numeric,
    max_value numeric,
    note text,
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid,
    updated_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
-- Краткая выжимка по тендеру для руководства (см. 2026_09_tender_briefs.sql).
CREATE TABLE IF NOT EXISTS public.tender_briefs (
    tender_id uuid NOT NULL,
    summary_text text NOT NULL DEFAULT '',
    fact_category_ids uuid[],
    updated_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- Рассылка замечаний проверки в Telegram (см. 2026_09_verification_telegram.sql).
CREATE TABLE IF NOT EXISTS public.telegram_links (
    user_id uuid NOT NULL,
    chat_id bigint NOT NULL,
    telegram_username text,
    linked_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.telegram_link_tokens (
    token_hash text NOT NULL,
    user_id uuid NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.telegram_bot_state (
    id smallint NOT NULL DEFAULT 1,
    bot_username text,
    last_seen_at timestamp with time zone,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.verification_notifications (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    recipient_user_id uuid NOT NULL,
    created_by uuid,
    status text NOT NULL DEFAULT 'pending',
    attempts integer NOT NULL DEFAULT 0,
    next_attempt_at timestamp with time zone NOT NULL DEFAULT now(),
    last_error text,
    telegram_message_id bigint,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    sent_at timestamp with time zone
);

CREATE TABLE IF NOT EXISTS public.verification_notification_items (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    notification_id uuid NOT NULL,
    finding_id uuid NOT NULL,
    recipient_user_id uuid NOT NULL,
    fingerprint text NOT NULL,
    resolver text NOT NULL,
    dedup_key text,
    verdict text,
    verdict_at timestamp with time zone
);

-- Журнал напоминаний «Перечня тендеров», выданных внешнему боту через API
-- (см. 2026_10_telegram_tender_bot.sql, 2026_10_tender_registry_api.sql).
CREATE TABLE IF NOT EXISTS public.telegram_tender_reminders (
    chat_id bigint NOT NULL,
    registry_id uuid NOT NULL,
    kind text NOT NULL,
    due_on date NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    attempts integer NOT NULL DEFAULT 0,
    claimed_until timestamp with time zone,
    last_error text,
    telegram_message_id bigint,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    sent_at timestamp with time zone
);

-- Машинный доступ к API (страница «Настройки → Доступ к API»).
-- Секрет ключа в БД не хранится: только SHA-256 хеш и префикс для опознания.
CREATE TABLE IF NOT EXISTS public.api_keys (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    key_prefix text NOT NULL,
    key_hash text NOT NULL,
    scopes text[] NOT NULL DEFAULT '{}',
    allowed_tender_ids uuid[],
    expires_at timestamp with time zone,
    revoked_at timestamp with time zone,
    revoked_by uuid,
    last_used_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid NOT NULL
);
CREATE TABLE IF NOT EXISTS public.api_access_settings (
    id boolean NOT NULL DEFAULT true,
    archive_search_enabled boolean NOT NULL DEFAULT true,
    archive_read_enabled boolean NOT NULL DEFAULT true,
    archive_suggest_enabled boolean NOT NULL DEFAULT true,
    archive_compose_enabled boolean NOT NULL DEFAULT true,
    max_search_limit integer NOT NULL DEFAULT 200,
    max_candidate_limit integer NOT NULL DEFAULT 4000,
    max_suggest_queries integer NOT NULL DEFAULT 100,
    rate_limit_per_minute integer NOT NULL DEFAULT 120,
    call_log_retention_days integer NOT NULL DEFAULT 30,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_by uuid
);
CREATE TABLE IF NOT EXISTS public.api_call_log (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    api_key_id uuid,
    user_id uuid,
    method text NOT NULL,
    path text NOT NULL,
    status integer NOT NULL,
    duration_ms integer NOT NULL DEFAULT 0,
    error_code text,
    items_affected integer,
    dry_run boolean,
    called_at timestamp with time zone NOT NULL DEFAULT now()
);

-- ИИ-разбор находок проверки данных (см. 2026_09_verification_triage_ai.sql).
CREATE TABLE IF NOT EXISTS public.verification_ai_settings (
    id smallint NOT NULL DEFAULT 1,
    enabled boolean NOT NULL DEFAULT false,
    model_id text,
    allowed_tender_ids uuid[],
    max_findings_per_run integer NOT NULL DEFAULT 200,
    batch_size integer NOT NULL DEFAULT 8,
    max_output_tokens integer NOT NULL DEFAULT 3000,
    request_timeout_seconds integer NOT NULL DEFAULT 120,
    monthly_token_budget bigint NOT NULL DEFAULT 10000000,
    daily_request_limit integer NOT NULL DEFAULT 1000,
    last_test_at timestamp with time zone,
    last_test_model_id text,
    last_test_status text,
    last_test_error text,
    last_test_latency_ms integer,
    updated_by uuid,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.verification_ai_requests (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid,
    trigger_source text NOT NULL,
    status text NOT NULL,
    model_id text NOT NULL,
    prompt_version text NOT NULL,
    findings_count integer NOT NULL DEFAULT 0,
    assessed_count integer NOT NULL DEFAULT 0,
    prompt_tokens integer NOT NULL DEFAULT 0,
    completion_tokens integer NOT NULL DEFAULT 0,
    total_tokens integer NOT NULL DEFAULT 0,
    cost numeric(14, 8),
    latency_ms integer NOT NULL DEFAULT 0,
    error_code text,
    created_by uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.verification_ai_assessments (
    finding_id uuid NOT NULL,
    tender_id uuid NOT NULL,
    rule_code text NOT NULL,
    fingerprint text NOT NULL,
    prompt_version text NOT NULL,
    model_id text NOT NULL,
    label text NOT NULL,
    reason text NOT NULL DEFAULT '',
    evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
    downgraded boolean NOT NULL DEFAULT false,
    request_id uuid,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);

-- Объекты строительства (архивные и текущие) с адресом и координатами для карты
-- (см. 2026_10_construction_objects.sql).
CREATE TABLE IF NOT EXISTS public.construction_objects (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    area numeric,
    address text NOT NULL,
    latitude double precision,
    longitude double precision,
    status text NOT NULL DEFAULT 'archive',
    project_id uuid,
    commissioning_date date,
    customer text,
    commissioning_start_date date,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);
COMMENT ON COLUMN public.construction_objects.name IS 'Название объекта';
COMMENT ON COLUMN public.construction_objects.area IS 'Фактическая общая площадь, м²';
COMMENT ON COLUMN public.construction_objects.address IS 'Адрес объекта';
COMMENT ON COLUMN public.construction_objects.latitude IS 'Широта для карты; задаётся вместе с долготой';
COMMENT ON COLUMN public.construction_objects.longitude IS 'Долгота для карты; задаётся вместе с широтой';
COMMENT ON COLUMN public.construction_objects.status IS 'Состояние: archive — построен, current — текущий объект';
COMMENT ON COLUMN public.construction_objects.project_id IS 'Связанный проект (projects); при удалении проекта обнуляется';
COMMENT ON COLUMN public.construction_objects.commissioning_date IS 'Дата ввода в эксплуатацию';
COMMENT ON COLUMN public.construction_objects.sort_order IS 'Порядок в списке внутри статуса';
COMMENT ON COLUMN public.construction_objects.created_by IS 'Пользователь, создавший запись';

-- Фотографии объектов строительства, байты в БД
-- (см. 2026_10_construction_object_photos.sql).
CREATE TABLE IF NOT EXISTS public.construction_object_photos (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    object_id uuid NOT NULL,
    mime text NOT NULL,
    content bytea,
    storage_key text,
    thumb_mime text NOT NULL,
    thumb bytea,
    thumb_storage_key text,
    width integer NOT NULL,
    height integer NOT NULL,
    size_bytes integer NOT NULL,
    caption text,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);
COMMENT ON TABLE public.construction_object_photos IS 'Фотографии объектов строительства (байты в БД)';
COMMENT ON COLUMN public.construction_object_photos.object_id IS 'Объект (construction_objects); при удалении объекта фото удаляются';
COMMENT ON COLUMN public.construction_object_photos.mime IS 'Тип полного изображения: jpeg, webp или png';
COMMENT ON COLUMN public.construction_object_photos.content IS 'Полное изображение (сжато браузером, до 1,5 МБ)';
COMMENT ON COLUMN public.construction_object_photos.thumb_mime IS 'Тип миниатюры: jpeg, webp или png';
COMMENT ON COLUMN public.construction_object_photos.thumb IS 'Миниатюра (до 200 КБ)';
COMMENT ON COLUMN public.construction_object_photos.width IS 'Ширина полного изображения, px';
COMMENT ON COLUMN public.construction_object_photos.height IS 'Высота полного изображения, px';
COMMENT ON COLUMN public.construction_object_photos.size_bytes IS 'Размер полного изображения, байт';
COMMENT ON COLUMN public.construction_object_photos.caption IS 'Подпись к фото (необязательна)';
COMMENT ON COLUMN public.construction_object_photos.sort_order IS 'Порядок фото внутри объекта (первое — обложка)';
COMMENT ON COLUMN public.construction_object_photos.created_by IS 'Пользователь, загрузивший фото';

-- Документы объектов строительства (разрешения на ввод и т.п.), байты в БД
-- (см. 2026_10_construction_object_documents.sql).
CREATE TABLE IF NOT EXISTS public.construction_object_documents (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    object_id uuid NOT NULL,
    file_name text NOT NULL,
    mime text NOT NULL,
    content bytea,
    storage_key text,
    size_bytes integer NOT NULL,
    title text,
    doc_date date,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);
COMMENT ON TABLE public.construction_object_documents IS 'Документы объектов строительства: разрешения на ввод и т.п. (байты в БД)';
COMMENT ON COLUMN public.construction_object_documents.object_id IS 'Объект (construction_objects); при удалении объекта документы удаляются';
COMMENT ON COLUMN public.construction_object_documents.file_name IS 'Имя загруженного файла (без пути, до 200 символов)';
COMMENT ON COLUMN public.construction_object_documents.mime IS 'Тип файла по его байтам: pdf, jpeg, png, tiff или webp';
COMMENT ON COLUMN public.construction_object_documents.content IS 'Содержимое файла (до 25 МБ)';
COMMENT ON COLUMN public.construction_object_documents.size_bytes IS 'Размер файла, байт';
COMMENT ON COLUMN public.construction_object_documents.title IS 'Название документа (необязательно, до 300 символов)';
COMMENT ON COLUMN public.construction_object_documents.doc_date IS 'Дата документа (необязательна)';
COMMENT ON COLUMN public.construction_object_documents.sort_order IS 'Порядок документов внутри объекта';
COMMENT ON COLUMN public.construction_object_documents.created_by IS 'Пользователь, загрузивший документ';

-- Просмотры страниц портала для статистики использования
-- (см. 2026_10_page_views.sql).
CREATE TABLE IF NOT EXISTS public.page_views (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    user_id uuid NOT NULL,
    page text NOT NULL,
    viewed_at timestamp with time zone NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.page_views IS 'Просмотры страниц портала (для статистики использования)';
COMMENT ON COLUMN public.page_views.page IS 'Путь-шаблон страницы без query и id, например /positions/:id';

-- Решения «расценка по реальному аналогу» (пилот), см. 2026_10_analog_applications.sql.
CREATE TABLE IF NOT EXISTS public.analog_applications (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    idempotency_key uuid NOT NULL,
    tender_id uuid NOT NULL,
    client_position_id uuid NOT NULL,
    import_session_id uuid NOT NULL,
    source_position_id uuid NOT NULL,
    source_tender_id uuid NOT NULL,
    source_item_ids uuid[] NOT NULL,
    new_item_ids uuid[] NOT NULL,
    scale_mode text NOT NULL,
    scale_factor numeric NOT NULL,
    source_volume numeric,
    target_volume numeric,
    copy_prices boolean NOT NULL,
    source_fingerprint text NOT NULL,
    target_fingerprint text NOT NULL,
    source_snapshot jsonb NOT NULL,
    request jsonb NOT NULL,
    result jsonb NOT NULL,
    status text NOT NULL DEFAULT 'applied',
    created_by uuid NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    reverted_by uuid,
    reverted_at timestamp with time zone
);
COMMENT ON TABLE public.analog_applications IS 'Решения «расценка по реальному аналогу»: что взято из позиции-источника, правила масштаба и цен, созданные строки';

-- «Вопросы и уточнения» по тендеру (см. incremental/2026_11_tender_qa.sql).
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
    updated_by uuid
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
    created_by uuid
);
COMMENT ON TABLE public.tender_qa_question_versions IS 'Версии текста вопроса (снимок внешних полей)';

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
    storage_key text,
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
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.tender_qa_packages IS 'Пакеты вопросов, сформированные для заказчика (Excel хранится в БД)';
COMMENT ON COLUMN public.tender_qa_packages.public_id IS 'Публичный ID пакета вида TH-P-XXXXXXXX';
COMMENT ON COLUMN public.tender_qa_packages.sent_at IS 'Момент подтверждения отправки';
COMMENT ON COLUMN public.tender_qa_packages.sent_date IS 'Дата исходящего письма';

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
    active boolean NOT NULL DEFAULT true
);
COMMENT ON TABLE public.tender_qa_package_items IS 'Строки пакета: снимок текста вопроса на момент формирования';
COMMENT ON COLUMN public.tender_qa_package_items.external_id IS 'ID строки вида TH-XXXXXXXX (в форме для заказчика)';
COMMENT ON COLUMN public.tender_qa_package_items.active IS 'false после отмены пакета';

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
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.tender_qa_answers IS 'Подтверждённые официальные ответы заказчика';
COMMENT ON COLUMN public.tender_qa_answers.text_hash IS 'sha256 нормализованного текста';

CREATE TABLE IF NOT EXISTS public.tender_qa_sources (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    file_content bytea,
    storage_key text,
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
    created_by uuid
);
COMMENT ON TABLE public.tender_qa_sources IS 'Источники ответов и переноса: Excel, письмо, выгрузка Google Таблиц';
COMMENT ON COLUMN public.tender_qa_sources.content_sha256 IS 'xlsx — sha файла; email — sha(норм. текст|from|date); legacy — sha файла';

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
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.tender_qa_import_rows IS 'Черновики строк предпросмотра импорта ответов';
COMMENT ON COLUMN public.tender_qa_import_rows.binding_confirmed IS 'true автоматически только для exact; для остальных — после PATCH координатора';

CREATE TABLE IF NOT EXISTS public.tender_qa_answer_questions (
    answer_id uuid NOT NULL,
    question_id uuid NOT NULL,
    version_no integer NOT NULL,
    supersedes_answer_id uuid
);
COMMENT ON TABLE public.tender_qa_answer_questions IS 'Связь ответ—вопрос; версия ответа считается по вопросу';

CREATE TABLE IF NOT EXISTS public.tender_qa_answer_sources (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    answer_id uuid NOT NULL,
    source_id uuid NOT NULL,
    locator text NOT NULL DEFAULT '',
    fragment text
);
COMMENT ON TABLE public.tender_qa_answer_sources IS 'Источники ответа (письмо, вложение, лист Excel)';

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
    updated_by uuid
);
COMMENT ON TABLE public.tender_qa_clarifications IS 'Уточнения по ТЗ и проверки расчёта';
COMMENT ON COLUMN public.tender_qa_clarifications.proposed_text IS 'Редакция СУ-10';
COMMENT ON COLUMN public.tender_qa_clarifications.required_text IS 'Что учесть в расчёте';

CREATE TABLE IF NOT EXISTS public.tender_qa_clarification_links (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    clarification_id uuid NOT NULL,
    question_id uuid NOT NULL,
    answer_id uuid
);
COMMENT ON TABLE public.tender_qa_clarification_links IS 'Связь уточнения с вопросом (и ответом)';

CREATE TABLE IF NOT EXISTS public.tender_qa_attachments (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    owner_type text NOT NULL,
    owner_id uuid NOT NULL,
    file_name text NOT NULL,
    mime text NOT NULL,
    size_bytes integer NOT NULL,
    sha256 text NOT NULL,
    content bytea,
    storage_key text,
    is_external boolean NOT NULL DEFAULT false,
    origin text,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);
COMMENT ON TABLE public.tender_qa_attachments IS 'Вложения (байты в БД) к вопросам, ответам, уточнениям и строкам импорта';
COMMENT ON COLUMN public.tender_qa_attachments.owner_id IS 'id владельца; FK нет (полиморфная связь), проверяется приложением';
COMMENT ON COLUMN public.tender_qa_attachments.is_external IS 'Можно показывать заказчику (в форме)';
COMMENT ON COLUMN public.tender_qa_attachments.origin IS '''upload'' или ''xlsx:Лист!F36''';

CREATE TABLE IF NOT EXISTS public.tender_qa_audit (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    tender_number text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid,
    action text NOT NULL,
    user_id uuid,
    at timestamp with time zone NOT NULL DEFAULT now(),
    details jsonb
);
COMMENT ON TABLE public.tender_qa_audit IS 'Журнал действий по вопросам и уточнениям';



-- БСМ (базовая стоимость материалов) по тендеру (см. incremental/2026_12_tender_bsm.sql).
CREATE TABLE IF NOT EXISTS public.tender_bsm_items (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL,
    seed_key text,
    material_name_id uuid,
    detail_cost_category_id uuid,
    material_type public.material_type,
    name text NOT NULL,
    unit_code text NOT NULL,
    quantity numeric,
    price_per_unit numeric NOT NULL DEFAULT 0,
    quote_link text,
    usage_count integer NOT NULL DEFAULT 0,
    kp_file_id uuid,
    deleted_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.tender_bsm_items IS 'БСМ: базовая стоимость материалов по тендеру — снимок материалов расчёта (посев на сервере) + правки пользователя';
COMMENT ON COLUMN public.tender_bsm_items.seed_key IS 'Ключ посева из расчёта (материал|затрата|ед.|цена в копейках); NULL — строка добавлена вручную';
COMMENT ON COLUMN public.tender_bsm_items.deleted_at IS 'Мягкое удаление: повторный посев не возвращает удалённое';
COMMENT ON COLUMN public.tender_bsm_items.usage_count IS 'Число строк расчёта в группе; 0 у ручных и у выпавших из расчёта';
COMMENT ON COLUMN public.tender_bsm_items.kp_file_id IS 'Файл КП портала (tender_kp_files), к которому вручную привязана строка; при удалении файла — NULL (см. incremental/2026_12_tender_bsm_kp_file.sql)';

-- КП тендера: файлы коммерческих предложений (см. incremental/2026_12_tender_kp_files.sql).
CREATE TABLE IF NOT EXISTS public.tender_kp_files (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    folder text NOT NULL DEFAULT '',
    file_name text NOT NULL,
    mime text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    storage_key text NOT NULL,
    origin text NOT NULL DEFAULT 'portal',
    source_path text,
    source_modified_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    created_by uuid
);
COMMENT ON TABLE public.tender_kp_files IS 'КП тендера: файлы коммерческих предложений (содержимое в S3, область kp-files)';
COMMENT ON COLUMN public.tender_kp_files.tender_number IS 'Номер тендера без версии (btrim), без FK';
COMMENT ON COLUMN public.tender_kp_files.folder IS 'Раздел: путь внутри «002 Папка для загрузки КП» через «/»; пусто — корень';
COMMENT ON COLUMN public.tender_kp_files.origin IS 'portal — загружено в портал; gdrive — перенос с Google Диска';
COMMENT ON COLUMN public.tender_kp_files.source_path IS 'Путь на Google Диске (перенос)';
COMMENT ON COLUMN public.tender_kp_files.source_modified_at IS 'Дата изменения на Google Диске (перенос)';
COMMENT ON COLUMN public.tender_kp_files.created_by IS 'NULL у перенесённых с Google Диска';

-- КП тендера: внешние ссылки на файлы (см. incremental/2026_12_tender_kp_share_links.sql).
CREATE TABLE IF NOT EXISTS public.tender_kp_share_links (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    file_id uuid NOT NULL,
    token_hash text NOT NULL,
    expires_at timestamp with time zone,
    created_by uuid NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    revoked_at timestamp with time zone,
    revoked_by uuid,
    open_count integer NOT NULL DEFAULT 0,
    last_opened_at timestamp with time zone,
    token text
);
COMMENT ON TABLE public.tender_kp_share_links IS 'КП тендера: внешние ссылки на файл (открытие без входа в портал, со сроком, отзываемые)';
COMMENT ON COLUMN public.tender_kp_share_links.file_id IS 'Файл КП; при удалении файла ссылки удаляются';
COMMENT ON COLUMN public.tender_kp_share_links.token_hash IS 'sha256 (hex) токена ссылки; сам токен хранится только у постоянной ссылки (token)';
COMMENT ON COLUMN public.tender_kp_share_links.expires_at IS 'Срок действия ссылки: по истечении открытие даёт 410; NULL — бессрочно';
COMMENT ON COLUMN public.tender_kp_share_links.created_by IS 'Кто создал ссылку (users.id)';
COMMENT ON COLUMN public.tender_kp_share_links.revoked_at IS 'Когда ссылка отозвана; NULL — не отозвана';
COMMENT ON COLUMN public.tender_kp_share_links.revoked_by IS 'Кто отозвал ссылку (users.id)';
COMMENT ON COLUMN public.tender_kp_share_links.open_count IS 'Сколько раз ссылку открывали (счётчик, дублирует журнал)';
COMMENT ON COLUMN public.tender_kp_share_links.last_opened_at IS 'Последнее открытие; NULL — не открывали';
COMMENT ON COLUMN public.tender_kp_share_links.token IS 'Токен постоянной ссылки (хранится открыто, чтобы показывать её повторно); у ссылок со сроком NULL';

CREATE TABLE IF NOT EXISTS public.tender_kp_share_opens (
    id bigint GENERATED ALWAYS AS IDENTITY NOT NULL,
    link_id uuid NOT NULL,
    opened_at timestamp with time zone NOT NULL DEFAULT now(),
    ip text,
    user_agent text
);
COMMENT ON TABLE public.tender_kp_share_opens IS 'КП тендера: журнал открытий внешних ссылок (только GET, не HEAD)';
COMMENT ON COLUMN public.tender_kp_share_opens.ip IS 'IP получателя (X-Real-IP / X-Forwarded-For / адрес соединения)';
COMMENT ON COLUMN public.tender_kp_share_opens.user_agent IS 'User-Agent получателя, обрезан до 500 символов';
