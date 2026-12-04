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

## Внешние ссылки

Файл КП можно отдать получателю без входа в портал: ссылка со сроком, отзывается, открытия журналируются.
Миграция `2026_12_tender_kp_share_links.sql` (таблицы `tender_kp_share_links`, `tender_kp_share_opens`);
выкатка: миграция → бэкенд → фронтенд.

- Токен — 12 символов base62 `[0-9A-Za-z]` (`crypto/rand`, rejection sampling). В БД только `sha256` hex
  (`token_hash`); токен возвращается один раз, при создании.
- Права: создавать и смотреть — участник раздела (как просмотр КП); отзывать — автор ссылки или координатор (иначе 403).
  Файл должен принадлежать тендеру `{number}`, иначе 404.

`POST /api/v1/tender-kp/{number}/files/{id}/share-links` — тело `{"ttl_days": 1|7|30}` (иное — 400).
201: `{"id","url","expires_at"}`; `url` = `AppBaseURL` (без хвостового `/`) + `/k/` + токен,
например `https://gp.su10.ru/k/A1b2C3d4E5f6`. Если `APP_BASE_URL` пуст — `url` относительный (`/k/…`).

Отдельный домен ссылок: необязательная `KP_SHARE_BASE_URL` (например `https://kp.su10.ru`, читается в
`internal/config/config.go`). Задана — `url` = `KP_SHARE_BASE_URL` (без хвостового `/`) + `/` + токен, например
`https://kp.su10.ru/A1b2C3d4E5f6`. Пуста — схема выше. Значение должно быть http(s) origin без пути, query и
fragment; невалидное — предупреждение в логе при старте и откат на схему `AppBaseURL` + `/k/` (старт не валится).
Маршрут бэкенда прежний (`/k/{token}`, от `Host` не зависит); nginx домена ссылок проксирует `/<токен>` на него:

```nginx
server {
    server_name kp.su10.ru;
    location ~ "^/([0-9A-Za-z]{12})$" {
        proxy_pass http://127.0.0.1:3006/k/$1;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
    }
    location / { return 404; }
}
```

`GET …/share-links` — 200 `{"items":[{"id","expires_at","created_at","created_by_name","revoked_at","open_count",
"last_opened_at","can_revoke","status":"active|expired|revoked"}]}`, новые сверху. `revoked` приоритетнее `expired`.

`DELETE …/share-links/{linkId}` — 204 (повторный отзыв тоже 204, `revoked_at` не меняется).

Публичный маршрут (без авторизации, на корне роутера, вне `authMW`): `GET|HEAD /k/{token}`; запасной длинный путь —
`/api/v1/public/kp-share/{token}` (тот же обработчик).
- Формат токена неверный или не найден — 404; отозвана или срок истёк — 410 (`Ссылка отозвана` /
  `Срок действия ссылки истёк`, `text/plain; charset=utf-8`).
- Иначе стрим из S3: `inline` для pdf/картинок, `attachment` для прочего; `Cache-Control: private, no-store`,
  `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow`, CSP sandbox, nosniff. ETag/304 нет.
- Открытие (только GET, не HEAD) пишется в `tender_kp_share_opens` (ip: `X-Real-IP` → первый `X-Forwarded-For` →
  адрес соединения; user agent до 500 символов) и увеличивает `open_count`/`last_opened_at`.
  Ошибка журнала логируется, файл отдаётся.

nginx (короткий путь `/k/` идёт на BFF; порт 3006 — `BFF_PORT` в `scripts/deploy-server.sh`):
```
location /k/ {
    proxy_pass http://127.0.0.1:3006;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```
Токен виден в пути запроса: `RequestLogger` бэкенда пишет `r.URL.Path` в лог, access-лог nginx тоже.

## БСМ

Строка БСМ (`tender_bsm_items`) привязывается вручную к файлу КП того же тендера: колонка `kp_file_id`
(`ON DELETE SET NULL` — удаление файла снимает привязку). Миграция `2026_12_tender_bsm_kp_file.sql`.

- `GET /api/v1/tenders/{id}/bsm` — у строк `kp_file_id` и `kp_file_name` (`null`, если не привязана).
- `PATCH /api/v1/tenders/{id}/bsm/items/{itemId}` — поле `kp_file_id`: нет — не трогать, `null` — снять,
  UUID — привязать. Файл должен быть из того же тендера (номер без версии, как в КП), иначе 400
  «Файл КП не относится к этому тендеру»; не UUID — 400.
- `POST /api/v1/tenders/{id}/bsm/kp-links` (без тела) → `{"links":[{"kp_file_id","url","expires_at"}]}`:
  по одной НОВОЙ внешней ссылке на 30 дней на каждый различный файл, привязанный к не удалённым строкам
  (повторный вызов создаёт новые: токен хранится только хэшем). Ссылки создаются тем же кодом, что и
  «Внешние ссылки» (автор — вызвавший, `url` — как у обычной внешней ссылки, см. `KP_SHARE_BASE_URL`). Нужен доступ к КП тендера
  (участник «Вопросов и уточнений», иначе 403). Нет привязанных файлов — `{"links":[]}`.
  Ссылки создаются по одной: при ошибке возвращается ошибка, уже созданные ссылки остаются и истекут сами.
