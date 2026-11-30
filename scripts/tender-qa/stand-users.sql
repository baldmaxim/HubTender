-- Пароли и вход для локального стенда «Вопросов и уточнений» (scripts/tender-qa/stand.sh).
-- Пароль всех четырёх сид-пользователей: qa-stand-123 (bcrypt через pgcrypto). Идемпотентен.
-- Только для тестовой БД hubtender_qa_test.
UPDATE auth.users
SET encrypted_password = crypt('qa-stand-123', gen_salt('bf', 10)),
    email_confirmed_at = COALESCE(email_confirmed_at, now())
WHERE email IN ('qa.coordinator@example.test', 'qa.ivanov@example.test',
                'qa.petrov@example.test', 'qa.sidorov@example.test');

UPDATE public.users
SET access_status = 'approved', access_enabled = true
WHERE email IN ('qa.coordinator@example.test', 'qa.ivanov@example.test',
                'qa.petrov@example.test', 'qa.sidorov@example.test');

-- Перечень: тендер 347 «Лот 30» (проверка переноса образца 347).
INSERT INTO public.tender_registry (id, title, client_name, sort_order, tender_number)
SELECT '34700000-0000-0000-0000-000000000347'::uuid, 'Лот 30', 'Заказчик Лот 30',
       (SELECT COALESCE(MAX(sort_order), 0) FROM public.tender_registry) + 1, '347'
WHERE NOT EXISTS (SELECT 1 FROM public.tender_registry WHERE tender_number = '347');
