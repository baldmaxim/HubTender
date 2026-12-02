# Вопросы и уточнения (Tender Q&A) — проект v1

Репозиторий: /home/usrr/VSCode/Odintsov/HUBTender. Go BFF backend/ (chi + pgx/v5, excelize v2.11), фронт src/ (React 18 + antd + SheetJS).
UI-тексты — по-русски. Файлы ≤ 600 строк (фронт-компоненты ≤ 500).

## РЕШЕНИЕ ПОЛЬЗОВАТЕЛЯ 30.11 (важнее §0–§1)
Вопросы, пакеты, ответы, уточнения привязаны к ТЕНДЕРУ БЕЗ ВЕРСИИ — они идут сквозь весь тендер. Ключ — `tender_number`
(text, btrim), а не tenders.id: колонку tender_id uuid FK → tenders заменить на `tender_number text NOT NULL` (без FK, без каскада —
удаление любой версии расчёта вопросы не трогает). API по-прежнему принимает любой tenders.id / registry id и разрешает его в номер;
функцию qa_canonical_tender_id заменить на разрешение номера. Статусы close/reopen из шага 1a пользователь подтвердил.
Уточнение API (30.11): в пути — номер тендера (`/tender-qa/{number}/…`), расчётный тендер не обязателен; см. §0 и §3.

## 0. Привязка и доступ
- Ключ — `tender_number` (text, btrim), тендер БЕЗ версии: вопросы идут сквозь весь тендер, к версии расчёта не привязаны,
  удаление любой версии их не трогает. Все QA-эндпоинты принимают номер в пути (URL-декодируется, btrim). Номер валиден,
  если он есть в `tender_registry.tender_number` или `tenders.tender_number` (после btrim), иначе 404 `QA_NOT_FOUND`.
  Расчётный тендер НЕ обязателен: раздел работает и для записи перечня без расчёта.
- Вход из «Перечня тендеров»: `GET /api/v1/tender-registry/{registryId}/qa-anchor` →
  `{tender_number, title, client_name, object_address, has_calc_tender, calc_tender_id}`; реквизиты — из перечня, недостающие —
  из последней версии `tenders`; `calc_tender_id` — последняя версия расчёта или null. Нет номера → 404 `QA_NO_TENDER_NUMBER`
  «В карточке не указан номер тендера».
- Персональных прав на тендер в портале нет. Правила (проверка на сервере в каждом QA-хендлере, helper в services):
  - токены OAuth/MCP (`AuthUser.ClientID != ""` или `len(Scopes)>0`) → 403;
  - **участник** = роль в {administrator, director, developer} ИЛИ `access.HasAccess(access.GetAllowedPages(role, allowed_pages), "/tenders")` ИЛИ то же для "/positions" (с 30.11: инженеры работают в «Позициях заказчика»)
    (role/allowed_pages читать из public.users по user id; образец backend/internal/repository/analog_access.go);
  - **координатор** = участник И роль ∈ {administrator, developer, director, general_director, veduschiy_inzhener, senior_group}
    (константа `QACoordinatorRoles`);
  - нет доступа → 403 `QA_FORBIDDEN` «Нет доступа к разделу «Вопросы и уточнения»».
- Ответ `GET .../qa/me` → `{is_participant, is_coordinator, user_id}`.

## 1. Схема БД (миграция db/yandex/incremental/2026_11_tender_qa.sql + зеркало в db/yandex/sql/03_tables.sql, 04_functions.sql, 06_indexes_constraints.sql)
Все id `uuid DEFAULT gen_random_uuid()`, время `timestamptz DEFAULT now()`. Вместо `tender_id` во всех таблицах `tender_qa_*` —
`tender_number text NOT NULL` с `CHECK (btrim(tender_number) <> '')`, без FK и каскада на tenders; все UNIQUE/индексы — по `tender_number`.
FK на users ON DELETE SET NULL. `client_position_id` — FK на client_positions ON DELETE SET NULL (позиция любой версии с этим номером).
Оптимистичная блокировка: колонка `row_version int NOT NULL DEFAULT 1` у questions, clarifications, packages, import sources.
Выдача номеров (questions.seq, clarifications.seq, packages.number): в транзакции сначала `SELECT pg_advisory_xact_lock(hashtext('tender_qa:' || tender_number))`,
затем max+1 — параллельное добавление двумя участниками не даёт 500.
GRANT на новые таблицы/последовательности — как в соседних миграциях (см. §9).

`tender_qa_questions`
 id, tender_number NOT NULL, seq int NOT NULL (внутр. номер В-1, В-2… в тендере; UNIQUE(tender_number, seq)),
 direction text NOT NULL DEFAULT 'outgoing' CHECK IN ('outgoing','incoming'),
 status text NOT NULL DEFAULT 'draft' CHECK IN ('draft','review','ready','sent','partial','answered','closed','withdrawn'),
 current_version int NOT NULL DEFAULT 1,
 author_id uuid, responsible_id uuid, responsible_name text (исходное имя, если не связано с учёткой),
 section text, doc_cipher text, doc_sheet text, basis text, doc_link text,
 external_note text (пояснение для заказчика — в Excel только при явном выборе), internal_note text,
 parent_question_id uuid NULL → tender_qa_questions(id) ON DELETE SET NULL,
 client_position_id uuid NULL → client_positions(id) ON DELETE SET NULL (позиция любой версии с тем же tender_number — проверка в сервисе),
 decision_text text, decision_by uuid, decision_at timestamptz, acknowledged bool NOT NULL DEFAULT false,
 accounted_in_calc bool NOT NULL DEFAULT false, accounted_at timestamptz, accounted_by uuid, accounted_note text,
 return_reason text, withdraw_reason text, closed_at, closed_by,
 is_legacy bool NOT NULL DEFAULT false, legacy_key text, legacy_hash text, legacy_number text, legacy_sheet text, needs_review text (причина сверки),
 row_version, created_at, created_by, updated_at, updated_by.
 UNIQUE(tender_number, legacy_key) (NULL не мешает).

`tender_qa_question_versions`
 id, question_id NOT NULL CASCADE, version_no int NOT NULL, text text NOT NULL CHECK (btrim(text) <> ''),
 section, doc_cipher, doc_sheet, basis, external_note (снимок внешних полей), created_at, created_by. UNIQUE(question_id, version_no).

`tender_qa_packages`
 id, tender_number, number int NOT NULL (UNIQUE(tender_number, number)), public_id text NOT NULL UNIQUE (вид `TH-P-XXXXXXXX`),
 status text CHECK IN ('formed','sent','cancelled'), is_legacy bool DEFAULT false, legacy_key text (UNIQUE(tender_number, legacy_key)),
 template_version text NOT NULL ('base-v1' | 'legacy'), include_notes bool, include_attachments bool,
 file_content bytea NULL, file_name text, file_sha256 text,
 formed_at, formed_by, sent_at (момент подтверждения), sent_by, sent_date date (дата исходящего письма), outgoing_ref text,
 cancelled_at, cancelled_by, cancel_reason, row_version, created_at.

`tender_qa_package_items`
 id, package_id CASCADE, question_id CASCADE, question_version_id NOT NULL → versions(id),
 form_no int NOT NULL, external_id text NOT NULL UNIQUE (вид `TH-XXXXXXXX`, 8 символов base32 из случайных байт),
 text_snapshot text NOT NULL, ref_snapshot text, basis_snapshot text, note_snapshot text,
 active bool NOT NULL DEFAULT true (false после отмены пакета).
 UNIQUE(package_id, form_no), UNIQUE(package_id, question_id),
 UNIQUE INDEX ON (question_version_id) WHERE active  ← одна версия вопроса не может быть в двух живых пакетах.

`tender_qa_sources` (источник ответов или переноса)
 id, tender_number, kind CHECK IN ('xlsx','email','legacy_qa','legacy_tz'), status CHECK IN ('draft','confirmed') DEFAULT 'draft',
 file_content bytea, file_name, file_sha256, sheet_name, header_row int, column_map jsonb, package_id NULL,
 email_from, email_subject, email_date timestamptz, received_at timestamptz, email_message_id, email_link, email_text text,
 content_sha256 text NOT NULL (xlsx: sha файла; email: sha(норм. текст|from|date); legacy: sha файла),
 parsed jsonb (для legacy: распознанный результат), row_version, created_at, created_by.
 UNIQUE(tender_number, kind, content_sha256)  ← повтор файла/письма возвращает тот же источник.

`tender_qa_import_rows` (черновики предпросмотра)
 id, source_id CASCADE, locator text NOT NULL ('Лист!R12' | 'frag:3'), raw jsonb,
 form_no int, external_id text, question_text text, ref_text text, answer_text text,
 package_id NULL, proposed_question_ids uuid[] NOT NULL DEFAULT '{}', candidates jsonb (до 5 {question_id, seq, score, reason}),
 match_result text CHECK IN ('exact','review','duplicate','error','empty'), match_reason text,
 decision text CHECK IN ('pending','deferred','skipped','confirmed') DEFAULT 'pending', answer_kind text CHECK IN ('full','partial') DEFAULT 'full',
 binding_confirmed bool NOT NULL DEFAULT false (true автоматически только для exact; для review/error/ручной привязки — после PATCH координатора с question_ids),
 merge_into_answer_id uuid NULL (координатор: «это тот же ответ» — присоединить источник к существующему ответу без новой записи),
 confirmed_answer_id uuid NULL, updated_at. UNIQUE(source_id, locator).

`tender_qa_answers`
 id, tender_number, text text NOT NULL, text_hash text NOT NULL (sha256 нормализованного текста), kind CHECK IN ('full','partial'),
 answer_date date (дата письма/файла), received_at timestamptz, confirmed_at timestamptz NOT NULL, confirmed_by uuid,
 package_id NULL, created_at.
`tender_qa_answer_questions` (answer_id CASCADE, question_id CASCADE, version_no int NOT NULL, supersedes_answer_id uuid NULL,
 PK(answer_id, question_id), UNIQUE(question_id, version_no)) — общий ответ на несколько вопросов; версия ответа считается ПО ВОПРОСУ
 (уточнённый ответ = следующая version_no этого вопроса, supersedes = его предыдущий ответ).
`tender_qa_answer_sources` (id, answer_id CASCADE, source_id CASCADE, locator text, fragment text, UNIQUE(answer_id, source_id, locator)).

`tender_qa_clarifications`
 id, tender_number, seq int (UNIQUE(tender_number, seq)), kind CHECK IN ('tz_edit','calc_check'), section text NOT NULL,
 appendix text (приложение и номер пункта), clause text, original_text, proposed_text (Редакция СУ-10), rationale,
 required_text (что учесть), document_ref, responsible_id, responsible_name,
 exec_status CHECK IN ('open','in_progress','done','not_needed') DEFAULT 'open', note, pricing_note (Ценообразование), legend (Условные обозначения),
 is_legacy, legacy_key, legacy_hash, legacy_sheet, legacy_number, needs_review text, row_version, created_*, updated_*.
 UNIQUE(tender_number, legacy_key).
`tender_qa_clarification_links` (id, clarification_id CASCADE, question_id CASCADE, answer_id NULL → answers ON DELETE SET NULL,
 UNIQUE(clarification_id, question_id)).

`tender_qa_attachments`
 id, tender_number, owner_type CHECK IN ('question','answer','clarification','import_row'), owner_id uuid NOT NULL,
 file_name, mime, size_bytes, sha256, content bytea NOT NULL, is_external bool DEFAULT false, origin text ('upload'|'xlsx:Лист!F36'),
 created_at, created_by. INDEX(owner_type, owner_id).

`tender_qa_audit` (id bigserial, tender_number, entity_type, entity_id uuid, action text, user_id uuid, at timestamptz DEFAULT now(), details jsonb)
 Пишется приложением в той же транзакции. Действия: question.create/update/submit/approve/return/withdraw/close/reopen/version,
 question.decision/accounted, answer.manual, package.form/download/send/cancel, import.source/parse/confirm/row_update, legacy.apply,
 clarification.create/update/delete/link, attachment.upload/delete. Плюс `set_config('app.user_id', …, true)` в tx.

## 2. Статусы вопроса
draft «Черновик» → review «На проверке» → ready «Готов к отправке» → sent «Отправлен» → partial «Частичный ответ» / answered «Ответ получен» → closed «Закрыт»;
withdrawn «Снят» (координатор, с причиной).
- create: участник → draft; флаг `submit:true` → review. direction='incoming' (вопрос Заказчика) — в очередь отправки не попадает никогда.
- submit (автор/координатор): draft→review. approve (коорд.): review→ready. return (коорд., reason обяз.): review|ready→draft (если версия не в живом пакете).
- withdraw (коорд., reason обяз.): любой кроме closed → withdrawn (если версия в пакете 'formed' — 409, сначала отменить пакет).
- правка текста/полей: пока на вопрос нет ответа (`repository.QAEditableStatuses` = draft|review|ready|sent) — автор или коорд.; чужой инженер — 403. ready: у автора-не-координатора возвращает в review; sent правится без смены статуса. partial|answered|closed|withdrawn — 409 QA_INVALID_STATE (дальше только новая версия). Блокирует только версия в пакете `formed` (409 QA_LOCKED_IN_PACKAGE); отправленный пакет sent-вопрос не блокирует.
- вложения вопроса (`owner_type=question`): загрузка — коорд. всегда (кроме withdrawn), автор — в статусах `QAEditableStatuses`, иначе 403 / 409 QA_INVALID_STATE; удаление — автор вложения или коорд., для не-коорд. тоже только в этих статусах. В UI файлы добавляются (кнопка, Ctrl+V) и удаляются только при создании вопроса и в режиме «Редактировать»; в раскрытой строке и в «Подробнее» вне правки — только просмотр.
- новая версия после отправки (sent|partial|answered): `POST /questions/{id}/versions {text,…}` → current_version+1, status → review.
- close (автор, ответственный, коорд.): требует decision_text непустой ИЛИ acknowledged=true, иначе 422 QA_CLOSE_NEEDS_DECISION. reopen (коорд.): closed→answered|sent.
- decision_text, acknowledged, accounted_in_calc(+note) — меняет любой участник в любом статусе (кроме withdrawn).
- ручной ответ заказчика (`POST …/questions/{qid}/answers`): только координатор (участнику 403; ответы грузит администратор, инженер их не вводит и не меняет); вопрос должен быть исходящим и не closed/withdrawn (иначе 422); draft|review|ready|sent|partial → answered (answered остаётся), row_version+1.
- «не отправленный» исходящий вопрос = direction='outgoing' AND status IN ('draft','review','ready') (`repository.QAUnsentStatuses`): он кандидат пакета, допустим при формировании, и при `package send` все такие вопросы пакета → sent. Подтверждение ответа: full → answered; partial → partial (answered не понижать).
Ошибки: 409 `QA_CONFLICT` (row_version не совпал) с телом `{error:{code,message}, current:<актуальная запись>}`; 409 `QA_LOCKED_IN_PACKAGE`; 422 валидация.

## 3. API (все под authMW; префикс /api/v1; `{number}` — номер тендера без версии, URL-декодируется, btrim; см. §0)
Ответы в обёртке `{data: …}` как остальной BFF (renderJSON + dataEnvelope), ошибки — apierr.
- GET  /tender-registry/{registryId}/qa-anchor
- GET  /tender-qa/{number}/me
- GET  /tender-qa/{number}/questions?status=&section=&responsible_id=&package_id=&direction=&q=  → список: поля вопроса + text (текущей версии),
       last_answer {id,text,kind,version_no,confirmed_at} (последний подтверждённый по вопросу), packages [{id,number,status,form_no}], attachments_count
- POST /tender-qa/{number}/questions {text*, direction?, responsible_id?, section?, doc_cipher?, doc_sheet?, basis?, doc_link?, external_note?, internal_note?, parent_question_id?, submit?}
- GET  /tender-qa/{number}/questions/{qid} → вопрос + versions[] + answers[] (с sources[]: kind,file_name,sheet,locator,email_from,email_date,email_link,fragment; attachments[]) + packages[] (items с text_snapshot) + clarifications[] + attachments[] + audit[] (последние 50)
- PATCH /tender-qa/{number}/questions/{qid} {row_version*, …поля} — правка (правила §2)
- POST /tender-qa/{number}/questions/{qid}/actions {action: submit|approve|return|withdraw|close|reopen, reason?, row_version*}
- POST /tender-qa/{number}/questions/{qid}/versions {row_version*, text*, section?, doc_cipher?, doc_sheet?, basis?, external_note?}
- PATCH /tender-qa/{number}/questions/{qid}/decision {row_version*, decision_text?, acknowledged?, accounted_in_calc?, accounted_note?}
- POST /tender-qa/{number}/questions/{qid}/answers {text*} → 201 `{data: <QAAnswer как элемент answers[] карточки>}` — ответ заказчика вручную. Только координатор (тот же предикат, что у импорта; участнику — 403). Запись как у импорта (tender_qa_answers + answer_questions следующей version_no с supersedes_answer_id), но без источника: `sources:[]` — по этому признаку ответ «вручную»; `kind:'full'`, `answer_date` — сегодня (МСК), `received_at`/`confirmed_at` — now(), `confirmed_by` — текущий пользователь. Журнал: `answer.manual` у вопроса. text — trim, не пусто, ≤ 32000 символов (422); вопрос заказчика, closed, withdrawn — 422; нет вопроса — 404. Вложения к ответу (`owner_type=answer`) и к строкам импорта (`import_row`) добавляет только координатор; участнику — 403.
- GET/POST /tender-qa/{number}/clarifications ; PATCH/DELETE /tender-qa/{number}/clarifications/{cid} (row_version) ;
  PUT /tender-qa/{number}/clarifications/{cid}/links {links:[{question_id, answer_id?}]} ;
  POST /tender-qa/{number}/clarifications/{cid}/question {text*, …} → создаёт вопрос (draft) и связь.
- POST /tender-qa/{number}/attachments (multipart: owner_type, owner_id, is_external, file ≤ 15 МБ, тело ≤ 16 МБ) ; GET /tender-qa/{number}/attachments/{aid} (Content-Disposition attachment, nosniff; inline только png/jpeg/gif/webp) ; DELETE (автор/коорд.)
- GET  /tender-qa/{number}/users → [{id, full_name}] (для выбора ответственного)
- GET  /tender-qa/{number}/form → 200 xlsx (Content-Type как у файла пакета, `attachment`, имя «<номер> Вопросы и ответы.xlsx») — полная форма для заказчика, собирается на лету; любой участник раздела. Только чтение: пакет не создаётся, статусы не меняются, файл не хранится, журнал не пишется. Генератор — `qaxlsx.BuildFullForm` (форма пакета — `BuildCustomerForm`, не менялась). Лист «Вопросы»: строки 1–3 — заголовок по центру (A:E объединены; «Вопросы по тендеру на выполнение комплекса проектных, строительных, строительно-монтажных работ по строительству Объекта:» / «<название>» / «Расположенного по адресу: …»), строка 4 пустая, строка 5 — шапка (фон 595959, белый жирный): № | Раздел, шифр, лист | Вопросы участника тендера | Ответ Заказчика | Принятое решение; строка 6 — нумерация колонок 1–5 (фон 808080); далее группы по дате направления (по возрастанию; «Не направлено» — последней): голубая строка группы (B4C6E7; A — номер группы, C жирным «Направлено ДД.ММ.ГГГГ»), под ней вопросы. Дата направления = `sent_date` пакета (иначе `sent_at` по МСК) активной строки пакета текущей версии вопроса. Состав: исходящие вопросы кроме `withdrawn`, по `seq`; входящие не включаются. Строка вопроса: A = seq (В-N), B раздел/шифр/лист, C «Вопрос» (текущая версия + «Пояснение: external_note» + вложения), D текущий ответ (последний по version_no), E `decision_text`. Ширины 6/22/70/55/45, тонкие границы, перенос. Вложения вопроса идут ВСЕ, независимо от `is_external` (png/jpeg встраиваются картинкой под текстом, прочие — «Вложение: имя»; байты из S3 читаются без транзакции, сбой хранилища — 5xx, а не молчаливая форма без картинок). `internal_note` не выгружается.
Пакеты (координатор):
- GET  /tender-qa/{number}/packages ; GET /tender-qa/{number}/packages/candidates → не отправленные outgoing-вопросы (status draft|review|ready, текущая версия не в живом пакете)
- POST /tender-qa/{number}/packages {question_ids*[] (порядок = порядок на форме), include_notes?, include_attachments?} → формирует, хранит xlsx, status formed
- GET  /tender-qa/{number}/packages/{pid} (+items) ; GET /tender-qa/{number}/packages/{pid}/file (те же байты, ETag=sha)
- POST /tender-qa/{number}/packages/{pid}/send {row_version*, sent_date?, outgoing_ref?} ; POST …/cancel {row_version*, reason*} (только formed)
Импорт ответов (координатор):
- POST /tender-qa/{number}/imports/xlsx (multipart file ≤ 15 МБ) → {source, duplicate:bool, sheets:[{name, rows_preview: first 12 rows as string[][], detected:{header_row, columns:{form_no,external_id,question,ref,answer}}}], detected_package_id}
- POST /tender-qa/{number}/imports/email {from?, subject?, email_date?, received_at?, link?, message_id?, text*, package_id?} → source + rows
- POST /tender-qa/{number}/imports/{sid}/parse {sheet*, header_row*, columns*, package_id?} → пересобирает pending-строки, возвращает строки
- GET  /tender-qa/{number}/imports ; GET /tender-qa/{number}/imports/{sid} → source + rows (с кандидатами и картинками строки)
- PATCH /tender-qa/{number}/imports/{sid}/rows/{rowId} {question_ids?, decision?, answer_kind?, package_id?, merge_into_answer_id?}  (точные формы — блок «JSON пакетов и импорта» ниже, он главнее)
- POST /tender-qa/{number}/imports/{sid}/confirm {row_ids*[]} → {created, merged, versions, skipped, skipped_rows}
Перенос Google Sheets (координатор):
- POST /tender-qa/{number}/legacy/preview (multipart file) → report + file_sha256; В БД НИЧЕГО не пишет (только чтение для new/unchanged/changed)
- POST /tender-qa/{number}/legacy/apply (multipart: file + json-поле options {expected_sha256*, apply_changes?, sheet_direction?:{sheet:'outgoing'|'incoming'}})
  → файл передаётся повторно, sha должен совпасть с предпросмотром; пишет source(kind legacy_qa|legacy_tz, файл хранится для справки) + записи; → фактические числа
- GET /tender-qa/{number}/positions?q= → позиции (id, position_number, work_name) последней версии расчёта с этим номером, топ-20; нет расчёта → [] (для выбора позиции в вопросе)

### JSON пакетов и импорта (реализовано, главнее строк выше; всё в обёртке `{data: …}`, доступ — только координатор, иначе 403 QA_FORBIDDEN)
- **Пакет** `QAPackage`: `{id, tender_number, number, public_id, status:'formed'|'sent'|'cancelled', is_legacy, template_version, include_notes, include_attachments, file_name, file_sha256, has_file, formed_at, formed_by, formed_by_name, sent_at, sent_by, sent_by_name, sent_date:'YYYY-MM-DD'|null, outgoing_ref, cancelled_at, cancelled_by, cancelled_by_name, cancel_reason, row_version, created_at, items_count, items:[{question_id, question_seq, question_status, form_no, external_id, version_no, active, text_snapshot, ref_snapshot, basis_snapshot, note_snapshot}]}`. Байты файла в JSON не уходят: `GET …/packages/{pid}/file`.
- `GET …/packages/candidates` → массив вопросов того же вида, что список вопросов (`QAQuestionItem`). `POST …/packages` → 201 + пакет; `send`/`cancel` → 200 + пакет. Ошибки: 409 `QA_PACKAGE_CONFLICT` «Вопрос В-N уже в пакете №M», 409 `QA_CONFLICT` (+`current` = пакет), 409 `QA_INVALID_STATE`, 422 `QA_VALIDATION` (в т.ч. «Вопрос В-N уже отправлен или закрыт»). `send`: `sent_date` по умолчанию сегодня.
- **Источник** `QASource` (без file_content): `{id, tender_number, kind:'xlsx'|'email', status:'draft'|'confirmed', file_name, file_sha256, sheet_name, header_row, column_map:{form_no,external_id,question,ref,answer}|null, package_id, package_number, email_from, email_subject, email_date, received_at, email_message_id, email_link, email_text (null в списке), row_version, created_at, created_by, created_by_name, rows_total, rows_pending, rows_confirmed}`. `rows_pending` — строки pending/deferred, кроме `empty`; источник `confirmed`, когда таких нет.
- **Загрузка xlsx** `POST …/imports/xlsx` → 201 (повтор файла — 200, `duplicate:true`): `{source, duplicate, sheets:[{name, rows_preview:string[][], detected:{header_row, columns:{form_no,external_id,question,ref,answer}}}], detected_package_id|null, package_note}`; `columns` — индексы колонок 0-based, `-1` — нет. Чужой/отменённый public_id в файле игнорируется, причина — в `package_note`.
- **Письмо** `POST …/imports/email {from?, subject?, email_date?, received_at?, link?(http/https), message_id?, text*, package_id?}` → 201 (повтор — 200): `{source, rows:[строка], package_note, duplicate}`. Даты: RFC 3339 или `YYYY-MM-DD[ HH:MM]`/`DD.MM.YYYY` (без зоны — МСК). Текст — только текст (≤ 100 000 символов); public_id `TH-P-…` ищется в тексте.
- **Разбор** `POST …/imports/{sid}/parse {sheet*, header_row*, columns*, package_id?}` (для письма — только `package_id?`) → `{source, rows, package_note}`: pending-строки пересобираются, подтверждённые/отложенные/пропущенные переживают. `GET …/imports/{sid}` → `{source, rows}`.
- **Строка импорта** `QAImportRow`: `{id, source_id, locator:'Лист!R12'|'frag:3', raw, form_no, external_id, question_text, ref_text, answer_text, package_id, package_number, proposed_question_ids:[uuid], candidates:[{question_id, seq, score, reason, text(≤200 симв.)}], match_result:'exact'|'review'|'duplicate'|'error'|'empty', match_reason, decision:'pending'|'deferred'|'skipped'|'confirmed', answer_kind:'full'|'partial', binding_confirmed, merge_into_answer_id, confirmed_answer_id, updated_at, images:[QAAttachmentMeta]}`. Строка только с картинкой: `answer_text='(см. изображение)'`, `match_result` не `empty` (exact/duplicate → review), `binding_confirmed=false`. Картинки колонки «Вопрос» не импортируются.
- **PATCH строки** `{question_ids?:[uuid], decision?:'pending'|'deferred'|'skipped', answer_kind?, package_id?:uuid|null, merge_into_answer_id?:uuid|null}` → строка; `question_ids` → `binding_confirmed=true` (пустой массив снимает). Подтверждённая строка → 409 `QA_INVALID_STATE`; чужой/входящий вопрос → 422.
- **Подтверждение** `POST …/imports/{sid}/confirm {row_ids*}` → `{created, merged, versions, skipped, skipped_rows:[{row_id, reason}]}`: `created` — новые ответы, `merged` — строки, присоединённые к существующему ответу (совпал хэш с последним ответом ВСЕХ вопросов строки либо задан `merge_into_answer_id`), `versions` — вопросы, получившие ответ версии ≥ 2, `skipped` — не взятые строки. Статус вопроса меняется только из ready/sent/partial/answered. `answer_date` — по МСК: дата письма (иначе получения/загрузки) или дата загрузки файла.

### JSON переноса Google Sheets (реализовано, главнее строк выше; обёртка `{data: …}`, только координатор, иначе 403 QA_FORBIDDEN; тело ≤ 16 МБ, файл ≤ 15 МБ)
- **preview** `POST …/legacy/preview` (multipart `file`), в БД ничего не пишет → `{file_sha256, kind:'legacy_qa'|'legacy_tz'|'mixed', sheets:[{sheet, kind:'qa'|'tz_edit'|'stu'|'calc_check'|'unknown', direction:'outgoing'|'incoming'|'', direction_required, header_row, questions, answers, decisions, clarifications, skipped_template_rows, continuation_rows, groups:[{index, sent, sent_date:'YYYY-MM-DD'|null, label, row}], new, unchanged, changed}], disputed:[{sheet, row, reason}], changed_items:[{key, sheet, row, what}], totals:{questions, answers, decisions, clarifications, skipped_template_rows, continuation_rows, disputed, new, unchanged, changed}}`. Сверка по `(tender_number, legacy_key)` и `legacy_hash`; `what` — перечень изменившихся полей («ответ, решение»). В `disputed` кроме спорных строк парсера идут причины привязки ответственного («Ответственный не найден/неоднозначен: «…»»). Файл без листов QA/уточнений → 422.
- **apply** `POST …/legacy/apply` (multipart `file` + поле `options` = JSON `{expected_sha256*, apply_changes?, sheet_direction?:{"<лист>":"outgoing"|"incoming"}}`) → `{source_id, created:{questions, answers, packages, clarifications, attachments}, updated:{questions, answers, packages, clarifications, attachments}, unchanged, left_for_review, skipped_sheets:[{sheet, reason}], skipped_items:[{key, reason}]}`. `sha256(file) ≠ expected_sha256` → 409 `QA_LEGACY_CHANGED` «Файл изменился после предпросмотра — повторите предпросмотр»; нет `options`/`expected_sha256` → 400/422. `unchanged` и `left_for_review` — по вопросам и уточнениям. `skipped_sheets` — листы `direction_required` без выбора в `sheet_direction` («Направление листа не выбрано»); нераспознанные листы молча игнорируются. `left_for_review` = записи `changed` без `apply_changes` + `skipped_items` (изменение не применено: вопрос входит в пакет, сформированный в системе — причина «…пакет №N…»). `updated.packages` — существующие legacy-пакеты, в которые дописаны новые вопросы группы.
- Источник один на файл: `kind` = `legacy_qa`, если в файле есть лист QA (в т.ч. при `mixed`), иначе `legacy_tz`; `status='confirmed'`; в «Загрузки» (`/imports`) не попадает. Повтор того же файла возвращает тот же `source_id`. `legacy_hash` у изменённой записи обновляется только при реально применённом изменении. Локатор ответа — `Лист!R<строка>` (в §8 «Лист!G12» устарело). Ответственный: привязан → `responsible_id`, нет → `responsible_name` (исходное) + `needs_review`; `Ref` («Раздел, шифр, лист») целиком в `section`. Пакеты создаются только для исходящих листов; `sent_date` = дата группы.

## 4. Excel-форма для заказчика (template_version 'base-v1', excelize, только SetCellStr/SetCellInt — без формул)
Лист «Вопросы»: A1 «Вопросы участника тендера (ООО «СУ-10»)» ; A2 «Объект: <title>» (+ «, адрес: <object_address>» если есть в перечне) ;
A3 «Заказчик: <client_name>. Тендер № <tender_number>. Пакет вопросов № <N> от <dd.mm.yyyy>. ID пакета: <public_id>».
Строка 5 — шапка: «№» | «Раздел, шифр, лист» | «Вопрос» | «Основание» | «Ответ заказчика» | «ID строки (не изменять)».
С 6-й строки — вопросы в выбранном порядке; «№» = form_no 1..n; «Раздел, шифр, лист» = section, doc_cipher, doc_sheet через «, »;
«Вопрос» = текст версии (+ «\nПояснение: …» только при include_notes); колонка ответа — светло-жёлтая заливка; перенос текста, ширины 6/28/70/30/60/18; закрепление шапки.
Внутренние данные (автор, ответственный, internal_note, ссылки, решения СУ-10, расчёт) — НЕ выгружаются.
Текст пользователя: удалить управляющие символы (кроме \n\t), обрезать до 32 000 символов. Имя файла: «<tender_number> Вопросы пакет <N>.xlsx».
include_attachments: картинки (png/jpeg) вопросов с is_external=true — AddPicture в колонку «Вопрос» соответствующей строки (высота строки увеличена); прочие файлы — «Вложение: <имя>» в тексте.

## 5. Чтение ответного Excel
excelize, только значения (GetRows/GetCellValue: формулы не вычисляются, макросы не исполняются; .xlsm принимать как zip, VBA игнорировать).
Лимиты: файл ≤ 15 МБ, ≤ 20 листов, ≤ 5 000 строк на лист, ячейка ≤ 32 000 символов.
Автоопределение шапки: в первых 15 строках строка с «Вопрос» и «Ответ» → header_row; колонки по названию:
 form_no: «№»/«№ п/п»/«N»; external_id: «ID»; question: «Вопрос…»; ref: «Раздел…»/«шифр»; answer: «Ответ…»/«Ответ заказчика».
Пакет: поиск `TH-P-[A-Z0-9]{8}` в первых 6 строках любого листа → package_id. Картинки: GetPictureCells → картинки строк в attachments(owner import_row).
Строка-нумерация колонок (все ячейки — подряд идущие числа 1..k) пропускается.

## 6. Сопоставление (чистая функция, unit-тесты)
Вход: строка {external_id, form_no, question_text, ref, answer}, известный пакет (выбран/распознан), items всех неотменённых пакетов тендера
{item_id, package_id, package_number, form_no, external_id, question_id, text_snapshot}, вопросы тендера {id, seq, text, ref, direction, status}, подтверждённые ответы {question_id, text_hash}.
Порядок:
0. answer пустой → `empty` «Пустой ответ — вопрос остаётся открытым».
1. external_id задан: ищем среди items ЭТОГО тендера (если пакет известен — сначала в нём). Нет → `error` «ID строки не найден в этом тендере».
   Нашли: если question_text задан и сходство с text_snapshot < 0.6 → `review` «ID совпал, текст вопроса отличается»; иначе `exact` «Совпал ID строки».
2. пакет известен и form_no задан: item по (package, form_no). question_text задан: сходство ≥ 0.85 → `exact` «Пакет N, № M, текст совпал»; иначе `review` «Пакет N, № M, текст отличается».
   question_text нет → `review` «Пакет N, № M (текст вопроса в форме отсутствует)». Нет item → `error` «В пакете N нет вопроса № M».
3. иначе по тексту: normalize (нижний регистр, ё→е, только буквы/цифры, пробелы схлопнуть), сходство = Jaccard по словам ≥3 букв, плюс бонус 0.1 при совпадении ref.
   Кандидаты ≥ 0.5 (outgoing-вопросы), топ-5. Есть кандидаты → `review` «Совпадение по тексту, нужен выбор» (proposed = лучший); нет → `error` «Не найден вопрос».
4. proposed задан и для каждого proposed-вопроса уже есть подтверждённый ответ с тем же text_hash → `duplicate` «Такой ответ уже сохранён».
Направление: incoming-вопросы не предлагаются. Вопросы другого тендера недостижимы (все выборки по tender_number).
Письмо: текст делится на фрагменты по строкам, начинающимся с `^\s*(№\s*)?(\d{1,3})[.)]\s+` или `^\s*(Вопрос|Ответ)\s*(№\s*)?(\d{1,3})`; число → form_no;
без нумерации — один фрагмент на всё письмо (только текстовый поиск/ручной выбор).

## 7. Подтверждение ответов (одна транзакция; SELECT … FOR UPDATE строк источника)
Берём строки decision='pending' AND binding_confirmed AND proposed_question_ids непусто AND answer_text непуст (empty/неподтверждённые review не берутся —
пачкой подтверждаются только точные и вручную выбранные). PATCH строки с question_ids → binding_confirmed=true, match_result='review' остаётся, match_reason += «привязано вручную».
Проверка: все question_ids — этого тендера и outgoing, иначе 422.
Для каждой: h = sha256(normalize(answer_text)).
- merge_into_answer_id задан → answer_sources(этот ответ, source, locator) ON CONFLICT DO NOTHING → «merged» (письмо + вложение = одна запись с двумя источниками);
- иначе если у ВСЕХ questions последний ответ имеет text_hash = h → тот же путь «merged» к этому ответу;
- иначе новая запись answers; для каждого вопроса answer_questions(version_no = max по вопросу + 1, supersedes_answer_id = предыдущий ответ вопроса);
- answer_sources; картинки строки → owner_type='answer'; статус вопроса по kind; row.decision='confirmed', confirmed_answer_id.
Повторный confirm/вторая сессия: строки уже confirmed → не трогаются (FOR UPDATE + фильтр pending) → дублей нет.
source.status='confirmed', когда не осталось строк pending/deferred (кроме match_result='empty'); в Match уходит последний ответ каждого вопроса. Даты: answer_date = email_date::date или дата загрузки; received_at = source.received_at; confirmed_at = now().

## 8. Перенос Google Sheets (legacy)
Парсер (Go, excelize) по выгрузке .xlsx («Файл → Скачать → xlsx»):
Тип листа по шапке (поиск в первых 10 строках):
- QA: есть колонка вопроса («Вопросы участника тендера»/«Вопросы»/«Вопрос») и («Ответ Заказчика» или «Принят… решен…»). Колонки по названию:
  №, Ответственный, Дата, Дата получения ответа, Раздел/шифр/лист, Основание, Вопрос, Ответ Заказчика, Принятые решения СУ-10 / Принятое решение и обоснование.
  Шапка с объединёнными ячейками (A4:A5) — данные со строки после последней строки шапки; строка нумерации колонок (1..k) пропускается.
  Направление: колонка вопроса «Вопрос(ы) Заказчика» → incoming; лист «Вопросы» с «Вопросы участника тендера» → outgoing;
  лист с именем «Доп вопросы» (нормализация: регистр, ё→е, без пробелов/точек/дефисов, «допвопрос») или «других участник» в имени листа/заголовке вопроса → incoming
  без выбора: это вопросы другого подрядчика, пересланные заказчиком, помечаются «Доп. вопрос», в очередь отправки не попадают (sheet_direction может переопределить);
  любой другой лист → direction_required=true: до явного выбора координатором (sheet_direction в apply)
  строки этого листа не пишутся, в отчёте — «Направление листа не выбрано».
- TZ edit: есть «Редакция СУ-10» → kind tz_edit: «Наименование приложения, номер пункта»→appendix, «Наименование по ТЗ»→original_text,
  «Редакция СУ-10»→proposed_text, «Обоснование»→rationale, «Ответственный», «Ценообразование»→pricing_note, «Условные обозначения»→legend.
- «Требования СТУ/ТУ» → tz_edit (original_text=требования, rationale=Обоснование, note=Комментарий, section «Несоответствия СТУ/ТУ»).
- «Наименование работ» + «Статус выполнения» (без «Редакция СУ-10») → calc_check: required_text, rationale→document_ref, exec_status по тексту
  («выполн»/«учтен» → done, «в работе» → in_progress, «не треб» → not_needed, иначе open), section = имя листа.
- строки, где заполнен только №, — «пустые шаблонные строки», не переносятся (счётчик).
Групповые строки QA: ячейка, начинающаяся с «Направлено» (+ дата dd.mm.yyyy) → новая legacy-группа sent (sent_date); «Будет направлено» → группа не отправлена.
 Номер в A групповой строки игнорируется (в 347 он у обеих групп = 1). Групповая строка — та, где кроме №, заполнена только эта ячейка.
Строки: № пуст И пусто Ответственный/Дата/Раздел, но есть текст вопроса/ответа/решения → продолжение предыдущей записи (текст дописывается через \n),
 запись помечается needs_review «Строка-продолжение R… присоединена». № пуст, но есть свои Ответственный/Раздел → отдельный вопрос, needs_review «Нет номера в таблице».
Даты: Excel-серийные (46344) и строки dd.mm.yyyy. Ответственный: поиск users.full_name по фамилии (+инициалы); 0 или >1 совпадений → responsible_name = исходное, needs_review.
legacy_key = '<лист>|<группа k>|<№>' ; для строк без № — '<лист>|t:<первые 16 hex sha256(normalize(текст вопроса))>' ; legacy_hash = sha256(значимых полей). Повтор: ключ есть и hash тот же → unchanged; hash другой → changed
 (перезапись только при apply_changes=true, иначе на сверку); нет → new.
Запись (одна транзакция): группы sent → legacy-пакеты (status sent, number = следующий свободный, template_version 'legacy', file_content NULL)
 + items (form_no = №, text_snapshot, external_id генерируется); вопросы: is_legacy, статус: есть ответ → answered,
 в группе sent без ответа → sent, иначе review (в новый пакет попадут только после approve координатором);
 ответ → answers (source = legacy source, locator 'Лист!G12', answer_date = «Дата получения ответа»); решение → decision_text; «Принято к сведению» → acknowledged=true.
 Картинки листа: колонка вопроса → attachment вопроса, колонка ответа → attachment ответа.
Отчёт preview по листу: {sheet, kind, direction, header_row, questions, answers, clarifications, skipped_template_rows, groups[], disputed:[{row, reason}], new, unchanged, changed}.

## 9. Роли, среда, правила работы
- Координатор = роли `privilegedRoleCodes` (backend/internal/services/timeline.go:13-21: administrator, developer, director, general_director, senior_group)
  + veduschiy_inzhener. Константа `QACoordinatorRoles` в services/tender_qa_access.go. Участник — §0.
- Разрешение номера: Go-хелпер `ResolveTenderNumber` в repository (перечень или расчёты, после btrim); SQL-функции нет.
- GRANT не нужны: 08_permissions.sql — no-op, роль приложения — владелец схемы.
- Реальные данные (read-only проверка 30.11): у 79 из 84 номеров перечня есть расчётный тендер; 341 (v1,v2), 343 (v1–v3), 347 (v1,v2), 348 (v1); 228 нет ни в перечне, ни в расчётах.
- БД для проверок — ТОЛЬКО локальный Docker: контейнер `hubtender-qa-pg` (image postgres:17, порт 127.0.0.1:55460, БД `hubtender_qa_test`), схема накатывается
  скриптом scripts/tender-qa/test-db.sh (db/yandex/sql/*.sql по порядку, затем db/yandex/incremental/*.sql по имени; сид units/roles/users/tenders — минимальный).
  `.env` (DSN прода) не читать и не использовать. Чужие контейнеры (osp-test-pg-*, quantor-minio и т.д.) не трогать.
- Go: локально нет; `docker run --rm -v "$PWD/backend":/src -w /src -v hubtender-gomod:/go/pkg/mod --network host golang:1.25 go test ./...` под `nice -n 19`.
  Интеграционные тесты: `HUBTENDER_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:55460/hubtender_qa_test?sslmode=disable` (имя БД содержит test).
- Фронт: `npm run lint` и `npx tsc -p tsconfig.json --noEmit` (полный `npm run build` может упасть по памяти — errno 1455, это не ошибка кода).
- Git: не коммитить, не переключать ветки, не трогать чужие изменённые файлы (UpdateBanner, Bsm, CostRedistribution) и xlsx/docx в корне.

## 10. Фронтенд
- Страница `/tender-qa?tender=<номер>[&tab=questions|clarifications|packages|imports]` (src/pages/TenderQa/TenderQa.tsx, вкладка рабочего стола, identityParam `tender`).
  Шапка: выбор тендера (номера схлопнуты по версиям), название, заказчик, ссылки на исходные Google-таблицы. Доступ: как у сервера — есть `/tenders` ИЛИ `/positions`
  (исключение в `hasPageAccess`, в `allowed_pages`/`ALL_PAGES` страница не выдаётся отдельно). Пункт меню — в группе «Данные по тендерам».
  Список слева, карточка справа (split при ширине раздела ≥ 1040 px; уже — карточка вместо списка с кнопкой «К списку»); обе части прокручиваются отдельно. Drawer нет.
- Точки входа: вкладка `qa` «Вопросы» карточки тендера (TenderMonitorModal) показывает сводку (TenderQaSummary) и кнопку «Открыть раздел»; кнопки «Вопросы»/«Уточнение ТЗ» на «Позициях заказчика» ведут на страницу с нужным tab.
- Код раздела: src/pages/Tenders/components/qa/ (TenderQaSection.tsx — корень; QuestionsView, QuestionPanel, QuestionForm, QuestionQuickAdd, ClarificationsView,
  ClarificationPanel, ClarificationQuickAdd, PackagesView, PackageWizard, ImportModal (шаги), LegacyImportModal, statusMeta.ts, hooks/useTenderQa*.ts);
  API-клиент src/lib/api/tenderQa.ts (типы — src/lib/api/tenderQa.types.ts) по образцу src/lib/api/tenderRegistry.ts.
- Корень: GET qa-anchor по registry id → 404 QA_NO_TENDER_NUMBER → antd Result с текстом сервера; 403 → «Нет доступа»; нет расчёта — не ошибка (`has_calc_tender=false`).
  Сегменты: «Вопросы» | «Уточнения по ТЗ» | «Пакеты» (коорд.) | «Загрузки» (коорд.). Вопрос и уточнение добавляются строкой над списком (Ctrl+Enter; вопрос — черновик); коорд.: «Скачать форму для заказчика»,
  «Загрузить ответы», «Перенос из таблицы».
- Список вопросов: поиск + фильтры (статус, раздел, ответственный, пакет); колонки: В-№, статус (цветной тег), раздел/шифр/лист, текст (целиком),
  ответственный, последний ответ (целиком), «Учтено» (галочка), пакет. < 768 px — карточки вместо таблицы.
- Карточка вопроса — панель страницы справа от списка: блоки «Вопрос» (текст текущей версии, история версий), «Официальные ответы» (версии, источники
  со ссылками, картинки-превью через GET attachment), «Принятое решение СУ-10» (решение, «Принято к сведению», «Учтено в расчёте» + примечание), «Пакеты»,
  «Связанные уточнения», «Вложения», «Журнал». Действия по статусу и правам (§2). 409 QA_CONFLICT → уведомление «Запись изменил другой пользователь»
  и показ актуальной версии из `current` (форма перезаполняется, введённый текст пользователя остаётся в отдельном поле «Ваш вариант» для копирования).
- Все текстовые поля — с крестиком очистки (antd allowClear; для textarea — см. память antd-allowclear-font-size-16: font-size 16px на обёртке);
  тап-цели ≥ 44 px; цвета только через токены темы (antd token / CSS vars), без hex в компонентах.
- Пакеты: список (№, дата, статус «Сформирован/Отправлен/Отменён», кол-во, Скачать, Отметить отправленным (дата + ссылка), Отменить (причина)).
  «Скачать форму для заказчика» → мастер: кандидаты с чекбоксами и порядком (вверх/вниз), галочки «Добавить пояснения для заказчика», «Добавить картинки»,
  предпросмотр ровно тех колонок, что уйдут в Excel → «Сформировать и скачать». Кандидатов нет → Empty «Нет вопросов, готовых к отправке».
- «Загрузить ответы» → Modal на весь экран: шаг 1 источник (Excel: выбор файла; Письмо: отправитель, дата письма, дата получения, ссылка на оригинал, текст);
  шаг 2 (Excel) лист + строка шапки + сопоставление колонок (предзаполнено detected) + пакет; шаг 3 предпросмотр: ответ, предложенный вопрос (Select из
  вопросов тендера, мультивыбор для общего ответа), пакет, причина, результат (тег «Точное совпадение/Нужна проверка/Повтор/Ошибка/Пустой»), вид ответа
  (полный/частичный), «Тот же ответ, что…» (merge), «Отложить»; чекбоксы и «Подтвердить выбранные». Текст письма — только как текст (никакого HTML).
- «Перенос из таблицы»: файл → отчёт по листам (числа, спорные строки с причинами, new/unchanged/changed, выбор направления для листов direction_required,
  галочка «Применить изменения из таблицы») → «Записать» → фактические числа.
