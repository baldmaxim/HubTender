-- =============================================================================
-- 2026_12_tender_kp_files.sql — «КП тендера» (файлы коммерческих предложений).
--
-- SCOPE: новая таблица public.tender_kp_files (docs/TENDER_KP.md).
--
-- КЛЮЧ: привязка к ТЕНДЕРУ БЕЗ ВЕРСИИ — tender_number text (btrim), без FK, как в
-- «Вопросах и уточнениях». Допустимость номера (есть в tender_registry или tenders)
-- проверяет приложение.
-- РАЗДЕЛ: folder — относительный путь внутри «002 Папка для загрузки КП»
-- ('' — корень). Уникальность — (номер, раздел, имя без учёта регистра).
-- СОДЕРЖИМОЕ: только в S3 (storage_key обязателен, область kp-files).
-- origin='gdrive' — перенесено с Google Диска (cmd/kp-import), created_by у них NULL.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql.
-- GRANT и триггеры не нужны (см. 08_permissions.sql; аудит приложением не ведётся).
--
-- ИДЕМПОТЕНТНО И ПЕРЕЗАПУСКАЕМО: CREATE TABLE/INDEX IF NOT EXISTS.
-- ПОРЯДОК ВЫКАТКИ: миграция → бэкенд → фронтенд.
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- =============================================================================

BEGIN;

CREATE TABLE IF NOT EXISTS public.tender_kp_files (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tender_number text NOT NULL,
    folder text NOT NULL DEFAULT '',
    file_name text NOT NULL,
    mime text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    storage_key text NOT NULL,
    origin text NOT NULL DEFAULT 'portal' CHECK (origin IN ('portal', 'gdrive')),
    source_path text,
    source_modified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid
);

COMMENT ON TABLE public.tender_kp_files IS 'КП тендера: файлы коммерческих предложений (содержимое в S3, область kp-files)';
COMMENT ON COLUMN public.tender_kp_files.tender_number IS 'Номер тендера без версии (btrim), без FK';
COMMENT ON COLUMN public.tender_kp_files.folder IS 'Раздел: путь внутри «002 Папка для загрузки КП» через «/»; пусто — корень';
COMMENT ON COLUMN public.tender_kp_files.origin IS 'portal — загружено в портал; gdrive — перенос с Google Диска';
COMMENT ON COLUMN public.tender_kp_files.source_path IS 'Путь на Google Диске (перенос)';
COMMENT ON COLUMN public.tender_kp_files.source_modified_at IS 'Дата изменения на Google Диске (перенос)';
COMMENT ON COLUMN public.tender_kp_files.created_by IS 'NULL у перенесённых с Google Диска';

CREATE UNIQUE INDEX IF NOT EXISTS tender_kp_files_name_uq
    ON public.tender_kp_files (btrim(tender_number), folder, lower(file_name));
CREATE INDEX IF NOT EXISTS tender_kp_files_tender_idx
    ON public.tender_kp_files (btrim(tender_number));

COMMIT;
