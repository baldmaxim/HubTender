-- =============================================================================
-- 2026_12_tender_kp_share_permanent.sql — «КП тендера»: постоянные (бессрочные) ссылки.
--
-- SCOPE: public.tender_kp_share_links — expires_at допускает NULL (бессрочно), новая колонка
-- token и частичный уникальный индекс: у файла не больше одной живой постоянной ссылки —
-- docs/TENDER_KP.md, раздел «Внешние ссылки».
--
-- ТОКЕН: у постоянной ссылки токен хранится открыто (колонка token), чтобы показывать её
-- повторно. У ссылок со сроком token NULL: в БД по-прежнему только sha256 (token_hash).
-- CHECK на связь token и expires_at не добавляется намеренно: у старых ссылок без токена срок
-- может стать NULL отдельной операцией.
-- ВАЖНО: прежний бэкенд падает на expires_at IS NULL, поэтому ставить NULL старым ссылкам можно
-- только ПОСЛЕ выкатки нового бэкенда.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql.
-- GRANT и триггеры не нужны.
--
-- ИДЕМПОТЕНТНО И ПЕРЕЗАПУСКАЕМО: DROP NOT NULL, ADD COLUMN IF NOT EXISTS, CREATE INDEX IF NOT EXISTS.
-- ТРЕБУЕТ: 2026_12_tender_kp_share_links.sql (таблица tender_kp_share_links).
-- ПОРЯДОК ВЫКАТКИ: миграция → бэкенд → фронтенд.
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- =============================================================================

BEGIN;

ALTER TABLE public.tender_kp_share_links ALTER COLUMN expires_at DROP NOT NULL;

ALTER TABLE public.tender_kp_share_links ADD COLUMN IF NOT EXISTS token text NULL;

CREATE UNIQUE INDEX IF NOT EXISTS tender_kp_share_links_permanent_uq
    ON public.tender_kp_share_links (file_id)
    WHERE token IS NOT NULL AND revoked_at IS NULL;

COMMENT ON COLUMN public.tender_kp_share_links.token_hash IS 'sha256 (hex) токена ссылки; сам токен хранится только у постоянной ссылки (token)';
COMMENT ON COLUMN public.tender_kp_share_links.expires_at IS 'Срок действия ссылки: по истечении открытие даёт 410; NULL — бессрочно';
COMMENT ON COLUMN public.tender_kp_share_links.token IS 'Токен постоянной ссылки (хранится открыто, чтобы показывать её повторно); у ссылок со сроком NULL';

COMMIT;
