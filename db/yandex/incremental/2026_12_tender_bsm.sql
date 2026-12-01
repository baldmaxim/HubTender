-- =============================================================================
-- 2026_12_tender_bsm.sql — страница «БСМ» (базовая стоимость материалов по тендеру).
--
-- SCOPE: новая таблица public.tender_bsm_items.
--
--   Строка БСМ = группа материалов расчёта (материал + затрата + единица + цена
--   за ед. с доставкой) либо строка, добавленная вручную.
--   * seed_key — ключ посева из расчёта: `<material_name_id>|<detail_cost_category_id>|
--     <unit>|<цена в копейках>`; NULL — строка добавлена вручную. UNIQUE
--     (tender_id, seed_key): повторный посев/«Обновить из расчёта» идемпотентен.
--   * Посев делает сервер при первом открытии страницы (GET /tenders/{id}/bsm);
--     дальше количество/число позиций освежает POST …/bsm/refresh, а имя, единицу,
--     цену и ссылку правит пользователь — refresh их не трогает.
--   * deleted_at — мягкое удаление: повторный посев не возвращает удалённое
--     (ключ остаётся занятым).
--   * quantity/usage_count у строки, выпавшей из расчёта, обнуляются (строка
--     остаётся с ценой и ссылкой).
--
--   Реестр realtime (notify_row_change) на таблицу НЕ вешается: посев ~900 строк
--   дал бы шторм событий. updated_at выставляет приложение, триггер не нужен.
--
-- Каноничный аналог — db/yandex/sql/03_tables.sql, 06_indexes_constraints.sql.
-- GRANT не нужны (см. 08_permissions.sql).
--
-- Порядок выкатки: миграция → бэкенд → фронтенд. Идемпотентно.
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- =============================================================================

BEGIN;

CREATE TABLE IF NOT EXISTS public.tender_bsm_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tender_id uuid NOT NULL REFERENCES public.tenders(id) ON DELETE CASCADE,
    seed_key text NULL,
    material_name_id uuid NULL REFERENCES public.material_names(id) ON DELETE SET NULL,
    detail_cost_category_id uuid NULL REFERENCES public.detail_cost_categories(id) ON DELETE SET NULL,
    material_type public.material_type NULL,
    name text NOT NULL,
    unit_code text NOT NULL,
    quantity numeric NULL,
    price_per_unit numeric NOT NULL DEFAULT 0,
    quote_link text NULL,
    usage_count integer NOT NULL DEFAULT 0,
    deleted_at timestamptz NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tender_bsm_items_price_nonneg CHECK (price_per_unit >= 0),
    CONSTRAINT tender_bsm_items_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT tender_bsm_items_seed_uniq UNIQUE (tender_id, seed_key)
);

COMMENT ON TABLE public.tender_bsm_items IS 'БСМ: базовая стоимость материалов по тендеру — снимок материалов расчёта (посев на сервере) + правки пользователя';
COMMENT ON COLUMN public.tender_bsm_items.seed_key IS 'Ключ посева из расчёта (материал|затрата|ед.|цена в копейках); NULL — строка добавлена вручную';
COMMENT ON COLUMN public.tender_bsm_items.deleted_at IS 'Мягкое удаление: повторный посев не возвращает удалённое';
COMMENT ON COLUMN public.tender_bsm_items.usage_count IS 'Число строк расчёта в группе; 0 у ручных и у выпавших из расчёта';

COMMIT;
