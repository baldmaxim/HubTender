# КП тендера (файлы коммерческих предложений)

Раздел «КП» в карточке тендера (вкладка рядом с «Вопросы»). Замена папок Google Диска
`004 Тендеры 2026/<статус>/<NNN. Название>/002 Папка для загрузки КП/…`.

## Модель

- Привязка — к номеру тендера без версии (`tender_number text`, без FK), как в «Вопросах и уточнениях».
- Раздел (`folder`) — относительный путь внутри «002 Папка для загрузки КП», например `Механика`,
  `14-15/Гидроизоляция, кровля, сваи`; пустая строка — корень («Без раздела»).
- Содержимое — только в S3 (`storage_key` обязателен), область `kp-files`, scope = номер тендера.
  S3 выключен — загрузка отвечает 503.

```sql
CREATE TABLE public.tender_kp_files (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tender_number      text NOT NULL,
  folder             text NOT NULL DEFAULT '',
  file_name          text NOT NULL,
  mime               text NOT NULL DEFAULT 'application/octet-stream',
  size_bytes         bigint NOT NULL,
  sha256             text NOT NULL,
  storage_key        text NOT NULL,
  origin             text NOT NULL DEFAULT 'portal' CHECK (origin IN ('portal','gdrive')),
  source_path        text,          -- путь на Google Диске (перенос)
  source_modified_at timestamptz,   -- дата изменения на Диске (перенос)
  created_at         timestamptz NOT NULL DEFAULT now(),
  created_by         uuid           -- NULL у перенесённых
);
CREATE UNIQUE INDEX tender_kp_files_name_uq ON public.tender_kp_files (btrim(tender_number), folder, lower(file_name));
CREATE INDEX tender_kp_files_tender_idx ON public.tender_kp_files (btrim(tender_number));
```

Нормализация `folder`: сегменты по `/` (и `\`), trim каждого, пустые выкинуть, `.`/`..` — 400, склейка через `/`,
длина ≤ 300. Имя файла: только базовое имя (без пути), trim, не пустое, ≤ 255.

## Доступ

- Читать, скачивать, загружать — участник «Вопросов» (те же правила: роль-обход или доступ к `/tenders` или `/positions`).
- Удалять — автор файла (`created_by` = текущий) или координатор (`QACoordinatorRoles`). Перенесённые — только координатор.
- Номер тендера не найден — 404 (та же проверка, что у «Вопросов»).

## API (JSON snake_case)

`GET /api/v1/tender-kp/{number}/files`
```json
{ "can_upload": true,
  "files": [ { "id": "uuid", "folder": "Механика", "file_name": "КП ООО Х.pdf", "mime": "application/pdf",
               "size_bytes": 341234, "sha256": "…", "origin": "gdrive",
               "source_modified_at": "2026-11-19T05:59:28Z", "created_at": "…",
               "created_by_name": null, "can_delete": false } ] }
```
Сортировка: `folder`, затем `lower(file_name)`.

`POST /api/v1/tender-kp/{number}/files` — multipart, поля по порядку: `folder` (может быть пустым), `file` (один файл).
Лимит файла 300 МБ (413). Ответ 201 — объект файла как в списке. Тот же раздел + то же имя (без учёта регистра) — 409,
код `kp_file_exists`. S3 выключен — 503.

`GET /api/v1/tender-kp/{number}/files/{id}` — поток файла; `?inline=1` — `Content-Disposition: inline`
(для pdf/картинок), иначе attachment. Кириллица — RFC 5987, ETag по sha256.

`DELETE /api/v1/tender-kp/{number}/files/{id}` — 204; объект в S3 удаляется после удаления строки.

## Перенос с Google Диска

`backend/cmd/kp-import --zip "КП Google Drive.zip" [--apply] [--only 341]` — по `Реестр КП.csv` из архива.
По умолчанию dry-run (только отчёт). Номер — из имени папки тендера `^(\d+(?:-\d+)?)\.`; нет в портале — пропуск с отчётом.
Повтор идемпотентен: существующие (номер, раздел, имя) пропускаются. `origin='gdrive'`, `created_by` NULL.
