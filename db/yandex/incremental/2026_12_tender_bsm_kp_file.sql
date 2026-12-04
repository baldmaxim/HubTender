-- =============================================================================
-- 2026_12_tender_bsm_kp_file.sql — БСМ: привязка строки к файлу КП портала.
--
-- SCOPE: колонка public.tender_bsm_items.kp_file_id → public.tender_kp_files(id).
--
--   Строка БСМ привязывается вручную к файлу КП тендера (docs/TENDER_KP.md, «БСМ»);
--   при выгрузке БСМ Заказчику для каждого привязанного файла создаётся внешняя
--   ссылка на 30 дней. Файл должен принадлежать тендеру строки (по номеру тендера
--   без версии) — это проверяет приложение. Удаление файла КП обнуляет привязку
--   (ON DELETE SET NULL), строка БСМ остаётся.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql.
-- GRANT и триггеры не нужны (см. 08_permissions.sql).
--
-- ИДЕМПОТЕНТНО И ПЕРЕЗАПУСКАЕМО: ADD COLUMN / CREATE INDEX IF NOT EXISTS.
-- ТРЕБУЕТ: 2026_12_tender_bsm.sql, 2026_12_tender_kp_files.sql.
-- ПОРЯДОК ВЫКАТКИ: миграция → бэкенд → фронтенд.
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- =============================================================================

BEGIN;

ALTER TABLE public.tender_bsm_items
    ADD COLUMN IF NOT EXISTS kp_file_id uuid REFERENCES public.tender_kp_files(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS tender_bsm_items_kp_file_idx
    ON public.tender_bsm_items (kp_file_id) WHERE kp_file_id IS NOT NULL;

COMMENT ON COLUMN public.tender_bsm_items.kp_file_id IS 'Файл КП портала (tender_kp_files), к которому вручную привязана строка; при удалении файла — NULL';

COMMIT;
