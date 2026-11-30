-- Файлы портала в S3 (Yandex Object Storage): ключ объекта рядом с bytea.
--
-- Файл лежит ЛИБО в bytea (как раньше), ЛИБО в S3 (storage_key = ключ объекта
-- `hubtender/<area>/<scope>/<uuid><ext>`). Чтение: storage_key → S3, иначе bytea.
-- Запись при включённом S3 — только в S3 (bytea = NULL). Старые строки переносит
-- `go run ./cmd/storage-backfill --apply`.
--
--   tender_qa_attachments.content        (+ storage_key)
--   tender_qa_packages.file_content      (+ storage_key)  -- уже NULLable: «файла нет» допустимо
--   tender_qa_sources.file_content       (+ storage_key)  -- уже NULLable: email-источники без файла
--   construction_object_documents.content (+ storage_key)
--   construction_object_photos.content, .thumb (+ storage_key, thumb_storage_key)
--
-- CHECK «bytea ИЛИ storage_key» — только там, где bytea был NOT NULL
-- (вложения, документы, фото); у пакетов и источников он бы запретил законный NULL.
--
-- Идемпотентно: повторный запуск безопасен.
--
-- ВНИМАНИЕ: НЕ применять к production вручную из кода. Применяет пользователь.
-- Порядок выкатки: миграция → бэкенд (S3_* в окружении) → backfill старых файлов.

BEGIN;

ALTER TABLE public.tender_qa_attachments ADD COLUMN IF NOT EXISTS storage_key text;
ALTER TABLE public.tender_qa_attachments ALTER COLUMN content DROP NOT NULL;

ALTER TABLE public.tender_qa_packages ADD COLUMN IF NOT EXISTS storage_key text;
ALTER TABLE public.tender_qa_sources ADD COLUMN IF NOT EXISTS storage_key text;

ALTER TABLE public.construction_object_documents ADD COLUMN IF NOT EXISTS storage_key text;
ALTER TABLE public.construction_object_documents ALTER COLUMN content DROP NOT NULL;

ALTER TABLE public.construction_object_photos ADD COLUMN IF NOT EXISTS storage_key text;
ALTER TABLE public.construction_object_photos ADD COLUMN IF NOT EXISTS thumb_storage_key text;
ALTER TABLE public.construction_object_photos ALTER COLUMN content DROP NOT NULL;
ALTER TABLE public.construction_object_photos ALTER COLUMN thumb DROP NOT NULL;

COMMENT ON COLUMN public.tender_qa_attachments.storage_key IS 'Ключ объекта в S3; если задан, content = NULL';
COMMENT ON COLUMN public.tender_qa_packages.storage_key IS 'Ключ объекта в S3; если задан, file_content = NULL';
COMMENT ON COLUMN public.tender_qa_sources.storage_key IS 'Ключ объекта в S3; если задан, file_content = NULL';
COMMENT ON COLUMN public.construction_object_documents.storage_key IS 'Ключ объекта в S3; если задан, content = NULL';
COMMENT ON COLUMN public.construction_object_photos.storage_key IS 'Ключ полного изображения в S3; если задан, content = NULL';
COMMENT ON COLUMN public.construction_object_photos.thumb_storage_key IS 'Ключ миниатюры в S3; если задан, thumb = NULL';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tender_qa_attachments_content_source_check'
                   AND conrelid = 'public.tender_qa_attachments'::regclass) THEN
        ALTER TABLE public.tender_qa_attachments ADD CONSTRAINT tender_qa_attachments_content_source_check
            CHECK (content IS NOT NULL OR storage_key IS NOT NULL) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'construction_object_documents_content_source_check'
                   AND conrelid = 'public.construction_object_documents'::regclass) THEN
        ALTER TABLE public.construction_object_documents ADD CONSTRAINT construction_object_documents_content_source_check
            CHECK (content IS NOT NULL OR storage_key IS NOT NULL) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'construction_object_photos_content_source_check'
                   AND conrelid = 'public.construction_object_photos'::regclass) THEN
        ALTER TABLE public.construction_object_photos ADD CONSTRAINT construction_object_photos_content_source_check
            CHECK (content IS NOT NULL OR storage_key IS NOT NULL) NOT VALID;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'construction_object_photos_thumb_source_check'
                   AND conrelid = 'public.construction_object_photos'::regclass) THEN
        ALTER TABLE public.construction_object_photos ADD CONSTRAINT construction_object_photos_thumb_source_check
            CHECK (thumb IS NOT NULL OR thumb_storage_key IS NOT NULL) NOT VALID;
    END IF;
END $$;

ALTER TABLE public.tender_qa_attachments VALIDATE CONSTRAINT tender_qa_attachments_content_source_check;
ALTER TABLE public.construction_object_documents VALIDATE CONSTRAINT construction_object_documents_content_source_check;
ALTER TABLE public.construction_object_photos VALIDATE CONSTRAINT construction_object_photos_content_source_check;
ALTER TABLE public.construction_object_photos VALIDATE CONSTRAINT construction_object_photos_thumb_source_check;

COMMIT;
