-- Минимальный сид локальной тестовой БД «Вопросов и уточнений» (hubtender_qa_test).
-- Применяется после схемы (db/yandex/sql + incremental). Идемпотентен.
-- НЕ для прода и не для БД без «test» в имени.

-- Справочники: по ним падают FK и старые интеграционные тесты repository.
INSERT INTO public.units (code, name) VALUES
  ('м2', 'м2'), ('м3', 'м3'), ('шт', 'шт'), ('м', 'м'), ('т', 'т'), ('кг', 'кг'), ('компл', 'компл')
ON CONFLICT (code) DO NOTHING;

INSERT INTO public.roles (code, name, is_system_role) VALUES
  ('administrator', 'Администратор', true),
  ('developer', 'Разработчик', true),
  ('director', 'Руководитель', true),
  ('general_director', 'Генеральный директор', true),
  ('senior_group', 'Старший группы', true),
  ('veduschiy_inzhener', 'Ведущий инженер', true),
  ('engineer', 'Инженер', true)
ON CONFLICT (code) DO NOTHING;

-- Пользователи. allowed_pages: '[]' — полный доступ; непустой массив — только перечисленное.
--   0000…0000  Itest Actor     administrator (ждут старые интеграционные тесты)
--   aaaa…0001  QA Координатор  administrator, полный доступ
--   aaaa…0002  Иванов Иван     engineer, ['/tenders', '/positions']
--   aaaa…0003  Петров Пётр     engineer, ['/tenders']
--   aaaa…0004  Сидоров Семён   engineer, ['/library']  (без /tenders и /positions — не участник)
INSERT INTO auth.users (id, email) VALUES
  ('00000000-0000-0000-0000-000000000000', 'itest.actor@example.test'),
  ('aaaaaaaa-0000-0000-0000-000000000001', 'qa.coordinator@example.test'),
  ('aaaaaaaa-0000-0000-0000-000000000002', 'qa.ivanov@example.test'),
  ('aaaaaaaa-0000-0000-0000-000000000003', 'qa.petrov@example.test'),
  ('aaaaaaaa-0000-0000-0000-000000000004', 'qa.sidorov@example.test')
ON CONFLICT (id) DO NOTHING;

INSERT INTO public.users (id, full_name, email, access_status, role_code, allowed_pages) VALUES
  ('00000000-0000-0000-0000-000000000000', 'Itest Actor', 'itest.actor@example.test', 'approved', 'administrator', '[]'),
  ('aaaaaaaa-0000-0000-0000-000000000001', 'QA Координатор', 'qa.coordinator@example.test', 'approved', 'administrator', '[]'),
  ('aaaaaaaa-0000-0000-0000-000000000002', 'Иванов Иван', 'qa.ivanov@example.test', 'approved', 'engineer', '["/tenders", "/positions"]'),
  ('aaaaaaaa-0000-0000-0000-000000000003', 'Петров Пётр', 'qa.petrov@example.test', 'approved', 'engineer', '["/tenders"]'),
  ('aaaaaaaa-0000-0000-0000-000000000004', 'Сидоров Семён', 'qa.sidorov@example.test', 'approved', 'engineer', '["/library"]')
ON CONFLICT (id) DO NOTHING;

-- Тендеры: 900 v1 и v2, 901 v1. «Вопросы и уточнения» привязаны к НОМЕРУ тендера (tender_number) без версии:
-- вопросы по 900 общие для v1 и v2 и не зависят от удаления любой из версий.
-- Триггер trigger_auto_create_tender_registry сам заводит строки tender_registry.
INSERT INTO public.tenders (id, title, client_name, tender_number, version, created_at) VALUES
  ('90000000-0000-0000-0000-000000000001', 'ЖК Тестовый', 'Заказчик Тест', '900', 1, now()),
  ('90000000-0000-0000-0000-000000000002', 'ЖК Тестовый', 'Заказчик Тест', '900', 2, now() - interval '1 day'),
  ('90000000-0000-0000-0000-000000000003', 'БЦ Другой', 'Другой заказчик', '901', 1, now())
ON CONFLICT (id) DO NOTHING;

-- Перечень: 900 (с адресом), 901, 999 (расчётного тендера нет — раздел QA работает и для него), строка без номера
-- (qa-anchor → 404 QA_NO_TENDER_NUMBER).
UPDATE public.tender_registry SET object_address = 'г. Тест, ул. Проверочная, 1' WHERE tender_number = '900';

INSERT INTO public.tender_registry (id, title, client_name, sort_order, tender_number)
SELECT v.id, v.title, v.client_name, (SELECT COALESCE(MAX(sort_order), 0) FROM public.tender_registry) + v.n, v.tender_number
FROM (VALUES
  (1, '99999999-0000-0000-0000-000000000999'::uuid, 'Тендер без расчёта', 'Заказчик Н', '999'),
  (2, '99999999-0000-0000-0000-000000000998'::uuid, 'Тендер без номера', 'Заказчик Б', NULL)
) AS v(n, id, title, client_name, tender_number)
WHERE NOT EXISTS (SELECT 1 FROM public.tender_registry r WHERE r.id = v.id);

-- Позиции заказчика (для привязки вопроса к позиции).
INSERT INTO public.client_positions (id, tender_id, position_number, work_name) VALUES
  ('90000000-0000-0000-0000-0000000000a1', '90000000-0000-0000-0000-000000000001', 1, 'Устройство фундаментной плиты'),
  ('90000000-0000-0000-0000-0000000000a2', '90000000-0000-0000-0000-000000000002', 1, 'Устройство фундаментной плиты'),
  ('90000000-0000-0000-0000-0000000000a3', '90000000-0000-0000-0000-000000000002', 2, 'Кладка наружных стен'),
  ('90000000-0000-0000-0000-0000000000b1', '90000000-0000-0000-0000-000000000003', 1, 'Позиция чужого тендера')
ON CONFLICT (id) DO NOTHING;
