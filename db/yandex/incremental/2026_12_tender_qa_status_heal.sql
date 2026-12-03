-- =============================================================================
-- 2026_12_tender_qa_status_heal.sql — лечение статусов вопросов («Вопросы и
-- уточнения») после багфикса подтверждения импорта ответов.
--
-- ЗАЧЕМ: подтверждение импорта создавало ответ, но не двигало статус вопросов
-- draft/review/ready (только ready/sent/partial/answered) — UI показывал «Без
-- ответа». Код исправлен (advanceAnsweredStatus); эта миграция чинит уже
-- накопленные данные.
--
-- ЧТО ЗАТРАГИВАЕТ: public.tender_qa_questions со статусом draft/review/ready,
-- у которых есть связь с ответом в tender_qa_answer_questions. Статус по виду
-- последней версии ответа (max version_no): partial → 'partial', иначе
-- 'answered'; row_version + 1, updated_at = now(). closed/withdrawn и вопросы
-- без ответов не меняются. На проде ожидается 25 вопросов тендера 346.
--
-- ИДЕМПОТЕНТНОСТЬ: после применения статусов draft/review/ready у вопросов с
-- ответами не остаётся — повторный запуск ничего не меняет.
--
-- Схема не меняется, зеркала в db/yandex/sql/ не нужно (только данные).
-- =============================================================================

BEGIN;

UPDATE public.tender_qa_questions q
SET status = CASE WHEN last.kind = 'partial' THEN 'partial' ELSE 'answered' END,
    row_version = q.row_version + 1,
    updated_at = now()
FROM (
    SELECT DISTINCT ON (aq.question_id) aq.question_id, a.kind
    FROM public.tender_qa_answer_questions aq
    JOIN public.tender_qa_answers a ON a.id = aq.answer_id
    ORDER BY aq.question_id, aq.version_no DESC
) last
WHERE last.question_id = q.id
  AND q.status IN ('draft', 'review', 'ready');

COMMIT;
