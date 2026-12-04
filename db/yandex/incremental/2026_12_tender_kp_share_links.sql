-- =============================================================================
-- 2026_12_tender_kp_share_links.sql — «КП тендера»: внешние ссылки на файлы.
--
-- SCOPE: новые таблицы public.tender_kp_share_links (ссылка со сроком, отзываемая) и
-- public.tender_kp_share_opens (журнал открытий) — docs/TENDER_KP.md, раздел «Внешние ссылки».
--
-- ТОКЕН: 12 случайных символов base62 отдаётся ТОЛЬКО при создании ссылки.
-- В БД — sha256 hex токена (token_hash); сам токен не хранится.
-- Открытие ссылки — без входа в портал: GET /k/{token} (запасной путь /api/v1/public/kp-share/{token}).
-- Удаление файла каскадно удаляет его ссылки, удаление ссылки — её журнал открытий.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql.
-- GRANT и триггеры не нужны (см. 08_permissions.sql; аудит приложением не ведётся).
--
-- ИДЕМПОТЕНТНО И ПЕРЕЗАПУСКАЕМО: CREATE TABLE/INDEX IF NOT EXISTS.
-- ТРЕБУЕТ: 2026_12_tender_kp_files.sql (таблица tender_kp_files).
-- ПОРЯДОК ВЫКАТКИ: миграция → бэкенд → фронтенд.
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- =============================================================================

BEGIN;

CREATE TABLE IF NOT EXISTS public.tender_kp_share_links (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    file_id uuid NOT NULL REFERENCES public.tender_kp_files(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    revoked_by uuid,
    open_count integer NOT NULL DEFAULT 0,
    last_opened_at timestamptz
);

COMMENT ON TABLE public.tender_kp_share_links IS 'КП тендера: внешние ссылки на файл (открытие без входа в портал, со сроком, отзываемые)';
COMMENT ON COLUMN public.tender_kp_share_links.file_id IS 'Файл КП; при удалении файла ссылки удаляются';
COMMENT ON COLUMN public.tender_kp_share_links.token_hash IS 'sha256 (hex) токена ссылки; сам токен не хранится';
COMMENT ON COLUMN public.tender_kp_share_links.expires_at IS 'Срок действия ссылки: по истечении открытие даёт 410';
COMMENT ON COLUMN public.tender_kp_share_links.created_by IS 'Кто создал ссылку (users.id)';
COMMENT ON COLUMN public.tender_kp_share_links.revoked_at IS 'Когда ссылка отозвана; NULL — не отозвана';
COMMENT ON COLUMN public.tender_kp_share_links.revoked_by IS 'Кто отозвал ссылку (users.id)';
COMMENT ON COLUMN public.tender_kp_share_links.open_count IS 'Сколько раз ссылку открывали (счётчик, дублирует журнал)';
COMMENT ON COLUMN public.tender_kp_share_links.last_opened_at IS 'Последнее открытие; NULL — не открывали';

CREATE INDEX IF NOT EXISTS tender_kp_share_links_file_idx
    ON public.tender_kp_share_links (file_id);

CREATE TABLE IF NOT EXISTS public.tender_kp_share_opens (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_id uuid NOT NULL REFERENCES public.tender_kp_share_links(id) ON DELETE CASCADE,
    opened_at timestamptz NOT NULL DEFAULT now(),
    ip text,
    user_agent text
);

COMMENT ON TABLE public.tender_kp_share_opens IS 'КП тендера: журнал открытий внешних ссылок (только GET, не HEAD)';
COMMENT ON COLUMN public.tender_kp_share_opens.ip IS 'IP получателя (X-Real-IP / X-Forwarded-For / адрес соединения)';
COMMENT ON COLUMN public.tender_kp_share_opens.user_agent IS 'User-Agent получателя, обрезан до 500 символов';

CREATE INDEX IF NOT EXISTS tender_kp_share_opens_link_idx
    ON public.tender_kp_share_opens (link_id, opened_at DESC);

COMMIT;
