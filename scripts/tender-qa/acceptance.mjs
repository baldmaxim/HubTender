#!/usr/bin/env node
// Сквозная приёмка «Вопросов и уточнений» по HTTP против локального стенда
// (scripts/tender-qa/stand.sh start). Только тестовая БД стенда.
//
//   node scripts/tender-qa/acceptance.mjs
//
// Окружение (необязательно):
//   QA_API=http://127.0.0.1:3105   адрес API
//   SKIP_APPLY=1                   сценарий 5 без записи (только preview)
//   LEGACY_NUMBER=347              номер тендера для переноса
// Отчёт: ~/.cache/hubtender-qa-stand/acceptance-report.txt
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(HERE, '../..');
const require = createRequire(join(ROOT, 'package.json'));
const XLSX = require('xlsx');

const API = process.env.QA_API || 'http://127.0.0.1:3105';
const PASSWORD = 'qa-stand-123';
const LEGACY_NUMBER = process.env.LEGACY_NUMBER || '347';
const SKIP_APPLY = process.env.SKIP_APPLY === '1';
const TS = Date.now();
const REPORT = join(homedir(), '.cache/hubtender-qa-stand/acceptance-report.txt');
const FILE_QA = join(ROOT, '347. Лот 30 (ЛСР) Форма Вопрос-ответ.xlsx');
const FILE_TZ = join(ROOT, '347. Лот 30 (ЛСР) Уточнение по ТЗ.xlsx');
const FILE_343 =
  '/home/usrr/VSCode/Odintsov/TENDER/Работа/ЭОМ/Объекты/343. БЦ Огни (Донстрой) /343. БЦ Огни (Донстрой) Уточнение по ТЗ.xlsx';

// ---------- вывод ----------
const lines = [];
let fails = 0;
let passes = 0;
const out = (s = '') => {
  console.log(s);
  lines.push(s);
};
const check = (name, ok, detail = '') => {
  if (ok) passes += 1;
  else fails += 1;
  out(`${ok ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`);
  return ok;
};
const info = (s) => out(`      ${s}`);
const sha = (buf) => createHash('sha256').update(buf).digest('hex');
const short = (v) => {
  const s = typeof v === 'string' ? v : JSON.stringify(v);
  return s && s.length > 300 ? s.slice(0, 300) + '…' : s;
};

// ---------- HTTP ----------
const tokens = {};
const login = async (email) => {
  const r = await fetch(`${API}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ email, password: PASSWORD }),
  });
  const j = await r.json();
  if (!r.ok || !j.access_token) throw new Error(`login ${email}: ${r.status}`);
  return j.access_token;
};

const call = async (who, method, path, body) => {
  const headers = { authorization: `Bearer ${tokens[who]}` };
  let payload;
  if (body instanceof FormData) payload = body;
  else if (body !== undefined) {
    headers['content-type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  const r = await fetch(`${API}${path}`, { method, headers, body: payload });
  const buf = Buffer.from(await r.arrayBuffer());
  let json = null;
  if ((r.headers.get('content-type') || '').includes('json')) {
    try {
      json = JSON.parse(buf.toString('utf8'));
    } catch {
      json = null;
    }
  }
  return { status: r.status, json, data: json?.data, buf, headers: r.headers, code: json?.error?.code };
};

const base = (n) => `/api/v1/tender-qa/${encodeURIComponent(n)}`;
const upload = (name, buf, extra = {}) => {
  const fd = new FormData();
  for (const [k, v] of Object.entries(extra)) fd.append(k, v);
  fd.append('file', new Blob([buf]), name);
  return fd;
};

const U = { coord: 'qa.coordinator@example.test', ivanov: 'qa.ivanov@example.test', petrov: 'qa.petrov@example.test', sidorov: 'qa.sidorov@example.test' };
const NAMES = ['QA Координатор', 'Иванов', 'Петров', 'Сидоров'];

// ---------- помощники сценариев ----------
const getQ = async (n, id, who = 'coord') => {
  const r = await call(who, 'GET', `${base(n)}/questions/${id}`);
  if (r.status !== 200) throw new Error(`GET question ${id}: ${r.status} ${short(r.json)}`);
  return r.data;
};
const qv = async (n, id) => (await getQ(n, id)).row_version;
const act = async (n, id, action, who = 'coord', extra = {}) => {
  const rv = await qv(n, id);
  return call(who, 'POST', `${base(n)}/questions/${id}/actions`, { action, row_version: rv, ...extra });
};
const mkQuestion = async (n, who, text, extra = {}) => {
  const r = await call(who, 'POST', `${base(n)}/questions`, { text, ...extra });
  if (r.status !== 201) throw new Error(`create question: ${r.status} ${short(r.json)}`);
  return r.data;
};
const toReady = async (n, id, who = 'ivanov') => {
  let r = await act(n, id, 'submit', who);
  if (r.status !== 200) throw new Error(`submit: ${r.status} ${short(r.json)}`);
  r = await act(n, id, 'approve', 'coord');
  if (r.status !== 200) throw new Error(`approve: ${r.status} ${short(r.json)}`);
};
const createRegistry = async (number, title) => {
  const r = await call('coord', 'POST', '/api/v1/tender-registry', { tender_number: number, title, client_name: 'Заказчик приёмки QA', sort_order: 0 });
  if (r.status !== 201) return false;
  const me = await call('coord', 'GET', `${base(number)}/me`);
  return me.status === 200;
};
const sheetRows = (buf) => {
  const wb = XLSX.read(buf, { type: 'buffer' });
  const ws = wb.Sheets[wb.SheetNames[0]];
  return { wb, ws, name: wb.SheetNames[0], rows: XLSX.utils.sheet_to_json(ws, { header: 1, defval: '', raw: false }) };
};

const ctx = {};

// ================= Сценарий 1 =================
const scenario1 = async () => {
  out('\n== Сценарий 1: параллельность, доступ, конфликты ==');
  const N = ctx.N;
  const mk = (who, i) => call(who, 'POST', `${base(N)}/questions`, { text: `S1 ${who} вопрос ${i} ${TS}` });
  const res = await Promise.all([
    ...[1, 2, 3, 4, 5].map((i) => mk('ivanov', i)),
    ...[1, 2, 3, 4, 5].map((i) => mk('petrov', i)),
  ]);
  const statuses = res.map((r) => r.status);
  check('1.1 10 параллельных вопросов → все 201', statuses.every((s) => s === 201), `статусы: ${statuses.join(',')}`);
  const seqs = res.map((r) => r.data?.seq);
  check('1.2 seq уникальны', new Set(seqs).size === 10 && seqs.every((s) => Number.isInteger(s)), `seq: ${seqs.slice().sort((a, b) => a - b).join(',')}`);
  ctx.s1q = res.find((r) => r.data?.id)?.data;

  const ivq = res[0].data;
  const att = await call('ivanov', 'POST', `${base(N)}/attachments`, upload('s1.txt', Buffer.from('внутреннее вложение S1'), { owner_type: 'question', owner_id: ivq.id, is_external: 'false' }));
  check('1.3 Иванов загрузил вложение к своему вопросу', att.status === 201 || att.status === 200, `status ${att.status} ${att.status >= 300 ? short(att.json) : ''}`);
  const aid = att.data?.id;
  const sl = await call('sidorov', 'GET', `${base(N)}/questions`);
  check('1.4 Сидоров: GET список → 403', sl.status === 403, `status ${sl.status} code ${sl.code}`);
  const sa = await call('sidorov', 'GET', `${base(N)}/attachments/${aid}`);
  check('1.5 Сидоров: скачивание вложения вопроса Иванова → 403', sa.status === 403, `status ${sa.status} code ${sa.code}`);
  const ia = await call('ivanov', 'GET', `${base(N)}/attachments/${aid}`);
  check('1.5b Иванов скачивает своё вложение (контроль) → 200, байты совпали', ia.status === 200 && ia.buf.toString() === 'внутреннее вложение S1', `status ${ia.status}`);

  // конфликт: два правки с одним row_version
  const q = await getQ(N, ivq.id);
  const rv = q.row_version;
  const [a, b] = await Promise.all([
    call('ivanov', 'PATCH', `${base(N)}/questions/${ivq.id}`, { row_version: rv, section: `Раздел-Иванов-${TS}` }),
    call('coord', 'PATCH', `${base(N)}/questions/${ivq.id}`, { row_version: rv, section: `Раздел-Координатор-${TS}` }),
  ]);
  const st = [a.status, b.status].sort();
  check('1.6 одинаковый row_version → один 200 и один 409', st[0] === 200 && st[1] === 409, `Иванов ${a.status}, координатор ${b.status}`);
  const loser = a.status === 409 ? a : b;
  const winner = a.status === 409 ? b : a;
  const winSection = a.status === 409 ? `Раздел-Координатор-${TS}` : `Раздел-Иванов-${TS}`;
  check('1.7 проигравший: 409 QA_CONFLICT с current', loser.code === 'QA_CONFLICT' && !!loser.json?.current, `code ${loser.code}, current ${loser.json?.current ? 'есть' : 'нет'}`);
  const after = await getQ(N, ivq.id);
  check('1.8 данные победителя не потеряны', after.section === winSection && winner.status === 200, `section=${after.section}`);
  check('1.9 current в 409 = данные победителя', loser.json?.current?.section === winSection, `current.section=${loser.json?.current?.section}`);
};

// ================= Сценарий 2 =================
const scenario2 = async () => {
  out('\n== Сценарий 2: проверка, пакет, форма, отправка ==');
  const N = ctx.N;
  const M = {
    internal: `ВНУТР-ЗАМЕТКА-${TS}`,
    doclink: `https://internal.example/doc-${TS}`,
    decision: `РЕШЕНИЕ-СУ10-${TS}`,
    extnote: `ПОЯСНЕНИЕ-ЗАКАЗЧИКУ-${TS}`,
  };
  ctx.markers = M;
  const users = await call('coord', 'GET', `${base(N)}/users`);
  const petrovId = users.data?.find((u) => /Петров/.test(u.full_name))?.id;
  const q1 = await mkQuestion(N, 'ivanov', `Уточните материал перегородок в осях А-Б ${TS}`, {
    section: 'АР', doc_cipher: 'ШИФР-1', doc_sheet: 'Лист 3', basis: 'п. 4.2 ТЗ',
    internal_note: M.internal, doc_link: M.doclink, external_note: M.extnote, responsible_id: petrovId,
  });
  const q2 = await mkQuestion(N, 'ivanov', `Какой класс бетона принять для фундаментной плиты ${TS}`, { section: 'КР', doc_cipher: 'ШИФР-2' });
  ctx.q1 = q1;
  ctx.q2 = q2;
  // решение СУ-10 с маркером (внутреннее) — до формирования пакета
  const dr = await call('coord', 'PATCH', `${base(N)}/questions/${q1.id}/decision`, { row_version: await qv(N, q1.id), decision_text: M.decision });
  check('2.0 внутреннее решение/заметка заданы заранее', dr.status === 200, `status ${dr.status}`);

  for (const q of [q1, q2]) {
    const s = await act(N, q.id, 'submit', 'ivanov');
    if (s.status !== 200) throw new Error(`submit ${q.id}: ${s.status} ${short(s.json)}`);
  }
  const rv = (await getQ(N, q1.id)).status;
  check('2.1 после submit статус review', rv === 'review', `status ${rv}`);
  for (const q of [q1, q2]) {
    const a = await act(N, q.id, 'approve', 'coord');
    if (a.status !== 200) throw new Error(`approve ${q.id}: ${a.status} ${short(a.json)}`);
  }
  const s1 = (await getQ(N, q1.id)).status, s2 = (await getQ(N, q2.id)).status;
  check('2.2 approve → оба ready', s1 === 'ready' && s2 === 'ready', `${s1}, ${s2}`);

  const cand = await call('coord', 'GET', `${base(N)}/packages/candidates`);
  const cids = (cand.data || []).map((c) => c.id);
  check('2.3 candidates содержит оба вопроса', cids.includes(q1.id) && cids.includes(q2.id), `candidates: ${cids.length}`);

  const pk = await call('coord', 'POST', `${base(N)}/packages`, { question_ids: [q1.id, q2.id], include_notes: false, include_attachments: false });
  check('2.4 POST packages → 201 formed', pk.status === 201 && pk.data?.status === 'formed', `status ${pk.status} ${pk.data?.status ?? short(pk.json)}`);
  const pkg = pk.data;
  ctx.pkg1 = pkg;
  const f1 = await call('coord', 'GET', `${base(N)}/packages/${pkg.id}/file`);
  const f2 = await call('coord', 'GET', `${base(N)}/packages/${pkg.id}/file`);
  check('2.5 файл дважды → байты идентичны (sha256)', f1.status === 200 && f2.status === 200 && sha(f1.buf) === sha(f2.buf), `${sha(f1.buf).slice(0, 12)} / ${sha(f2.buf).slice(0, 12)}`);
  check('2.5b sha256 файла = file_sha256 пакета', sha(f1.buf) === pkg.file_sha256, `file_sha256=${String(pkg.file_sha256).slice(0, 12)}`);
  const et = f1.headers.get('etag');
  info(`ETag: ${et}; имя: ${decodeURIComponent((f1.headers.get('content-disposition') || '').split("filename*=UTF-8''")[1] || f1.headers.get('content-disposition') || '')}`);
  ctx.pkg1Buf = f1.buf;

  let parsed;
  try {
    parsed = sheetRows(f1.buf);
  } catch (e) {
    check('2.6 файл открывается SheetJS', false, e.message);
    return;
  }
  check('2.6 файл открывается SheetJS', true, `лист «${parsed.name}», строк ${parsed.rows.length}`);
  const hdrRow = parsed.rows.find((r) => r.includes('Вопрос') && r.includes('Ответ заказчика'));
  const hdr = hdrRow || [];
  const need = ['№', 'Вопрос', 'Ответ заказчика'];
  const hasId = hdr.some((h) => /^ID строки/.test(h));
  check('2.7 шапка: «№», «Вопрос», «Ответ заказчика», «ID строки»', need.every((h) => hdr.includes(h)) && hasId, `шапка: ${JSON.stringify(hdr)}`);

  // внутренние данные: все листы + свойства + сырые части архива
  const wbAll = XLSX.read(f1.buf, { type: 'buffer', bookFiles: true });
  let haystack = '';
  for (const sn of wbAll.SheetNames) haystack += '\n' + XLSX.utils.sheet_to_csv(wbAll.Sheets[sn]);
  haystack += '\n' + JSON.stringify(wbAll.Props || {});
  let rawParts = 0;
  const files = wbAll.files || {};
  for (const [name, f] of Object.entries(files)) {
    const c = f?.content ?? f?._data;
    if (c) {
      rawParts += 1;
      haystack += '\n' + name + '\n' + (typeof c === 'string' ? c : Buffer.from(c).toString('utf8'));
    }
  }
  // сырой zip как последний рубеж: сканируем и байты как latin1/utf8
  haystack += '\n' + f1.buf.toString('latin1');
  check('2.8a контроль: вопросы в файле на месте (поиск утечек работает)', haystack.includes('Уточните материал перегородок') && haystack.includes('ШИФР-1'), 'текст и шифр найдены');
  const leaks = [...Object.values(M), ...NAMES, 'qa.ivanov', 'qa.petrov', 'example.test'].filter((m) => haystack.includes(m));
  check('2.8 в Excel нет внутренних данных (заметка, ссылка, решение, пояснение, ФИО, e-mail)', leaks.length === 0, leaks.length ? `утекло: ${leaks.join(' | ')}` : `просмотрено листов ${wbAll.SheetNames.length}, частей архива ${rawParts}`);
  info(`Props: ${short(wbAll.Props || {})}; части архива: ${Object.keys(files).filter(Boolean).join(', ')}`);

  const send = await call('coord', 'POST', `${base(N)}/packages/${pkg.id}/send`, { row_version: (await call('coord', 'GET', `${base(N)}/packages/${pkg.id}`)).data.row_version });
  check('2.9 send → пакет sent', send.status === 200 && send.data?.status === 'sent', `status ${send.status} ${send.data?.status ?? short(send.json)}`);
  const st = [(await getQ(N, q1.id)).status, (await getQ(N, q2.id)).status];
  check('2.10 вопросы пакета → sent', st.every((s) => s === 'sent'), st.join(','));

  const q3 = await mkQuestion(N, 'ivanov', `Нужна ли гидроизоляция парапетов ${TS}`);
  ctx.q3 = q3;
  await toReady(N, q3.id, 'ivanov');
  const cand2 = await call('coord', 'GET', `${base(N)}/packages/candidates`);
  const c2 = (cand2.data || []).map((c) => c.id);
  check('2.11 новый вопрос в candidates, отправленных нет', c2.includes(q3.id) && !c2.includes(q1.id) && !c2.includes(q2.id), `candidates: ${c2.length}`);
  const pk2 = await call('coord', 'POST', `${base(N)}/packages`, { question_ids: [q3.id] });
  const items2 = pk2.data?.items || [];
  check('2.12 второй пакет только с новым вопросом', pk2.status === 201 && items2.length === 1 && items2[0].question_id === q3.id, `status ${pk2.status}, items ${items2.length}, номер ${pk2.data?.number}`);
  const bad = await call('coord', 'POST', `${base(N)}/packages`, { question_ids: [q1.id] });
  check('2.13 отправленный вопрос в новый пакет → отказ 4xx', bad.status >= 400 && bad.status < 500, `status ${bad.status} ${bad.code}`);
  const qd = await mkQuestion(N, 'ivanov', `Черновик для формы заказчика ${TS}`);
  const cand3 = await call('coord', 'GET', `${base(N)}/packages/candidates`);
  check('2.14 черновик (не отправленный исходящий) — кандидат пакета', (cand3.data || []).some((c) => c.id === qd.id && c.status === 'draft'), `candidates: ${(cand3.data || []).length}`);
};

// ================= Сценарий 3 =================
const scenario3 = async () => {
  out('\n== Сценарий 3: ответы из Excel ==');
  const N = ctx.N;
  const NB = ctx.NB;
  // чужой тендер: вопрос → пакет → внешний ID
  const fq = await mkQuestion(NB, 'ivanov', `Вопрос чужого тендера ${TS}`);
  await toReady(NB, fq.id, 'ivanov');
  const fpk = await call('coord', 'POST', `${base(NB)}/packages`, { question_ids: [fq.id] });
  const foreignId = fpk.data?.items?.[0]?.external_id;
  check('3.0 чужой тендер: получен внешний ID строки', !!foreignId, `ID ${foreignId}`);

  const pkg = (await call('coord', 'GET', `${base(N)}/packages/${ctx.pkg1.id}`)).data;
  const items = pkg.items;
  const idQ1 = items.find((i) => i.question_id === ctx.q1.id)?.external_id;
  const idQ2 = items.find((i) => i.question_id === ctx.q2.id)?.external_id;
  ctx.idQ1 = idQ1;
  ctx.idQ2 = idQ2;

  // правим форму: колонки сохраняем, строки с 6-й переставляем, ответ — только для q1, + чужая строка
  const { wb, ws, name, rows } = sheetRows(ctx.pkg1Buf);
  const hIdx = rows.findIndex((r) => r.includes('Вопрос') && r.includes('Ответ заказчика'));
  const hdr = rows[hIdx];
  const colAns = hdr.indexOf('Ответ заказчика');
  const colId = hdr.findIndex((h) => /^ID строки/.test(h));
  const dataRows = rows.slice(hIdx + 1).filter((r) => r.some((c) => String(c).trim() !== ''));
  const rowQ1 = dataRows.find((r) => r[colId] === idQ1);
  const rowQ2 = dataRows.find((r) => r[colId] === idQ2);
  rowQ1[colAns] = `Принять кирпич, согласно п. 4.2. ${TS}`;
  const foreign = hdr.map(() => '');
  foreign[colId] = foreignId;
  foreign[colAns] = 'Ответ на строку чужого тендера';
  foreign[hdr.indexOf('Вопрос')] = `Вопрос чужого тендера ${TS}`;
  const reordered = [rowQ2, foreign, rowQ1]; // переставлено: было q1, q2
  const top = rows.slice(0, hIdx + 1);
  const aoa = [...top, ...reordered];
  const ws2 = XLSX.utils.aoa_to_sheet(aoa);
  ws2['!cols'] = ws['!cols'];
  wb.Sheets[name] = ws2;
  const buf = XLSX.write(wb, { type: 'buffer', bookType: 'xlsx' });
  ctx.answerFile = buf;
  const hdrAfter = sheetRows(buf).rows[hIdx];
  check('3.1 файл ответов собран, шапка сохранена', JSON.stringify(hdrAfter) === JSON.stringify(hdr), `колонок ${hdr.length}`);

  const up = await call('coord', 'POST', `${base(N)}/imports/xlsx`, upload('answers.xlsx', buf));
  check('3.2 загрузка xlsx → 201, duplicate=false', up.status === 201 && up.data?.duplicate === false, `status ${up.status} ${up.status >= 300 ? short(up.json) : ''}`);
  const d = up.data;
  const sheet = d.sheets[0];
  check('3.3 определены шапка и пакет', sheet.detected?.header_row >= 1 && d.detected_package_id === ctx.pkg1.id, `header_row ${sheet.detected?.header_row}, columns ${JSON.stringify(sheet.detected?.columns)}, package ${d.detected_package_id === ctx.pkg1.id ? 'тот' : d.detected_package_id}`);
  ctx.src = d.source;
  const pr = await call('coord', 'POST', `${base(N)}/imports/${d.source.id}/parse`, {
    sheet: sheet.name, header_row: sheet.detected.header_row, columns: sheet.detected.columns, package_id: d.detected_package_id,
  });
  check('3.4 parse → 200', pr.status === 200, `status ${pr.status} ${pr.status >= 300 ? short(pr.json) : ''}`);
  const prow = pr.data?.rows || [];
  const byId = (id) => prow.find((r) => r.external_id === id);
  const r1 = byId(idQ1), r2 = byId(idQ2), rf = byId(foreignId);
  check('3.5 строка с ответом → exact', r1?.match_result === 'exact', `${r1?.match_result} (${r1?.match_reason})`);
  check('3.6 пустая строка → empty', r2?.match_result === 'empty', `${r2?.match_result} (${r2?.match_reason})`);
  check('3.7 чужой ID → error', rf?.match_result === 'error', `${rf?.match_result} (${rf?.match_reason})`);
  info(`строк: ${prow.length}; locators: ${prow.map((r) => r.locator).join(', ')}`);

  const conf = await call('coord', 'POST', `${base(N)}/imports/${d.source.id}/confirm`, { row_ids: prow.map((r) => r.id) });
  check('3.8 confirm → created=1', conf.status === 200 && conf.data?.created === 1, `status ${conf.status} ${short(conf.data ?? conf.json)}`);
  const a1 = await getQ(N, ctx.q1.id), a2 = await getQ(N, ctx.q2.id);
  check('3.9 вопрос с ответом → answered, второй остаётся sent', a1.status === 'answered' && a2.status === 'sent', `${a1.status}, ${a2.status}`);
  check('3.10 ответ привязан к нужному вопросу (по ID, не по позиции)', (a1.answers || []).some((x) => (x.text || '').includes('кирпич')) && (a2.answers || []).length === 0, `answers q1=${(a1.answers || []).length} q2=${(a2.answers || []).length}`);
};

// ================= Сценарий 4 =================
const scenario4 = async () => {
  out('\n== Сценарий 4: повтор, письмо, решение, уточнение, закрытие ==');
  const N = ctx.N;
  const up = await call('coord', 'POST', `${base(N)}/imports/xlsx`, upload('answers.xlsx', ctx.answerFile));
  check('4.1 повторная загрузка того же файла → duplicate=true', up.status === 200 && up.data?.duplicate === true && up.data?.source?.id === ctx.src.id, `status ${up.status}, duplicate ${up.data?.duplicate}, тот же источник ${up.data?.source?.id === ctx.src.id}`);
  const g = await call('coord', 'GET', `${base(N)}/imports/${ctx.src.id}`);
  const rows = g.data?.rows || [];
  const conf = await call('coord', 'POST', `${base(N)}/imports/${ctx.src.id}/confirm`, { row_ids: rows.map((r) => r.id) });
  check('4.2 повторный confirm → created=0', conf.status === 200 && conf.data?.created === 0, short(conf.data ?? conf.json));

  // письмо с уточнённым ответом на q1
  const emailDate = '2026-11-20 10:30';
  const em = await call('coord', 'POST', `${base(N)}/imports/email`, {
    from: 'zakazchik@example.test', subject: 'Re: вопросы тендера', email_date: emailDate,
    text: `По вопросу о перегородках уточняем: применять газобетон D500, а не кирпич. ${TS}`,
  });
  check('4.3 письмо загружено → 201', em.status === 201, `status ${em.status} ${em.status >= 300 ? short(em.json) : ''}`);
  const erow = em.data?.rows?.[0];
  info(`строка письма: match=${erow?.match_result} (${erow?.match_reason}), locator=${erow?.locator}`);
  const pa = await call('coord', 'PATCH', `${base(N)}/imports/${em.data.source.id}/rows/${erow.id}`, { question_ids: [ctx.q1.id] });
  check('4.4 ручная привязка PATCH → binding_confirmed', pa.status === 200 && pa.data?.binding_confirmed === true, `status ${pa.status} ${pa.status >= 300 ? short(pa.json) : ''}`);
  const cf = await call('coord', 'POST', `${base(N)}/imports/${em.data.source.id}/confirm`, { row_ids: [erow.id] });
  check('4.5 confirm письма → created=1, versions=1', cf.status === 200 && cf.data?.created === 1 && cf.data?.versions === 1, short(cf.data ?? cf.json));
  const q1 = await getQ(N, ctx.q1.id);
  const vns = (q1.answers || []).map((a) => a.version_no).sort();
  check('4.6 в карточке версии ответа 1 и 2', vns.includes(2) && vns.includes(1), `version_no: ${vns.join(',')}`);
  const ans2 = (q1.answers || []).find((a) => a.version_no === 2);
  const src = ans2?.sources?.[0];
  check('4.6b источник версии 2: письмо (отправитель, дата)', src?.email_from === 'zakazchik@example.test' && !!src?.email_date, `${src?.kind} ${src?.email_from} ${src?.email_date}`);

  // решение
  const dec = await call('coord', 'PATCH', `${base(N)}/questions/${ctx.q1.id}/decision`, { row_version: q1.row_version, decision_text: `Принимаем газобетон D500 ${TS}`, accounted_in_calc: true, accounted_note: 'учтено в КП' });
  const q1b = await getQ(N, ctx.q1.id);
  check('4.7 decision: decision_text + accounted_in_calc=true', dec.status === 200 && q1b.accounted_in_calc === true && (q1b.decision_text || '').includes('газобетон'), `status ${dec.status}, accounted=${q1b.accounted_in_calc}`);

  // уточнение tz_edit + связь
  const cl = await call('coord', 'POST', `${base(N)}/clarifications`, {
    kind: 'tz_edit', section: 'АР', appendix: 'Приложение 2, п. 7', original_text: 'Перегородки кирпичные', proposed_text: 'Перегородки из газобетона D500', rationale: 'Ответ заказчика, версия 2',
  });
  check('4.8 уточнение tz_edit создано', cl.status === 201, `status ${cl.status} ${cl.status >= 300 ? short(cl.json) : ''}`);
  const lk = await call('coord', 'PUT', `${base(N)}/clarifications/${cl.data?.id}/links`, { links: [{ question_id: ctx.q1.id, answer_id: ans2?.id }] });
  check('4.9 связь уточнения с вопросом и ответом (PUT links)', lk.status === 200, `status ${lk.status} ${lk.status >= 300 ? short(lk.json) : ''}`);
  const q1c = await getQ(N, ctx.q1.id);
  const linked = (q1c.clarifications || []).find((c) => c.id === cl.data?.id || c.clarification_id === cl.data?.id);
  check('4.10 карточка вопроса показывает связанное уточнение', !!linked, linked ? `answer_id=${linked.answer_id ?? '—'}` : `clarifications: ${short(q1c.clarifications)}`);
  check('4.10b связь указывает на ответ версии 2', !linked || !linked.answer_id || linked.answer_id === ans2?.id, `answer_id ${linked?.answer_id}`);

  // ручной ответ заказчика: любой участник (не координатор) вносит ответ к вопросу
  const ma = await call('ivanov', 'POST', `${base(N)}/questions/${ctx.q3.id}/answers`, { text: `Гидроизоляция парапетов обязательна ${TS}` });
  const q3m = await getQ(N, ctx.q3.id);
  check('4.10c ручной ответ участника → 201, вопрос answered, ответ в карточке', ma.status === 201 && q3m.status === 'answered' && (q3m.answers || []).some((a) => a.id === ma.data?.id && a.version_no === 1 && (a.sources || []).length === 0), `status ${ma.status}, вопрос ${q3m.status} ${ma.status >= 300 ? short(ma.json) : ''}`);
  const me = await call('ivanov', 'POST', `${base(N)}/questions/${ctx.q3.id}/answers`, { text: '   ' });
  check('4.10d ручной ответ с пустым текстом → 422', me.status === 422, `status ${me.status} ${me.code}`);

  const cx = await act(N, ctx.q1.id, 'close', 'coord');
  const q1d = await getQ(N, ctx.q1.id);
  check('4.11 close → closed', cx.status === 200 && q1d.status === 'closed', `status ${cx.status}, вопрос ${q1d.status} ${cx.status >= 300 ? short(cx.json) : ''}`);
  const cq = await act(N, ctx.q2.id, 'close', 'coord');
  check('4.12 close без решения → 422 QA_CLOSE_NEEDS_DECISION', cq.status === 422 && cq.code === 'QA_CLOSE_NEEDS_DECISION', `status ${cq.status} ${cq.code}`);
};

// ================= Сценарий 5 =================
const countsOf = async (n) => {
  const [q, c, p, i] = await Promise.all(
    ['questions', 'clarifications', 'packages', 'imports'].map((k) => call('coord', 'GET', `${base(n)}/${k}`)),
  );
  return { questions: q.data?.length, clarifications: c.data?.length, packages: p.data?.length, imports: i.data?.length };
};
const fmtSheets = (rep) =>
  (rep.sheets || [])
    .map((s) => `  «${s.sheet}» [${s.kind}${s.direction ? '/' + s.direction : ''}${s.direction_required ? ', направление не выбрано' : ''}] вопросов ${s.questions}, ответов ${s.answers}, решений ${s.decisions}, уточнений ${s.clarifications}, шаблонных ${s.skipped_template_rows}, продолжений ${s.continuation_rows}, групп ${(s.groups || []).length}, new/unchanged/changed ${s.new}/${s.unchanged}/${s.changed}`)
    .join('\n');
const preview = (n, name, buf) => call('coord', 'POST', `${base(n)}/legacy/preview`, upload(name, buf));

const scenario5 = async () => {
  out('\n== Сценарий 5: перенос из Google Таблиц ==');
  const N = LEGACY_NUMBER;
  const me = await call('coord', 'GET', `${base(N)}/me`);
  if (me.status !== 200) {
    check('5.0 номер для переноса доступен', false, `status ${me.status}`);
    return;
  }
  const fileQa = readFileSync(FILE_QA);
  const before = await countsOf(N);
  info(`до preview (${N}): ${JSON.stringify(before)}`);
  const pv = await preview(N, 'qa.xlsx', fileQa);
  check('5.1 preview «Форма Вопрос-ответ» → 200', pv.status === 200, `status ${pv.status} ${pv.status >= 300 ? short(pv.json) : ''}`);
  const rep = pv.data;
  info(`kind=${rep.kind}, sha=${String(rep.file_sha256).slice(0, 12)}`);
  out(fmtSheets(rep));
  out(`      totals: ${JSON.stringify(rep.totals)}`);
  const disp = rep.disputed || [];
  out(`      спорных строк: ${disp.length}; первые 10:`);
  disp.slice(0, 10).forEach((d) => out(`        ${d.sheet}!R${d.row}: ${d.reason}`));
  const afterPv = await countsOf(N);
  check('5.2 preview ничего не пишет (вопросы/уточнения/пакеты/загрузки до = после)', JSON.stringify(before) === JSON.stringify(afterPv), `после: ${JSON.stringify(afterPv)}`);

  if (SKIP_APPLY) {
    info('SKIP_APPLY=1: apply пропущен');
  } else {
    // apply по номеру переноса одноразовый: если там уже есть вопросы (прошлый прогон) — свежий номер
    let AN = N;
    if (before.questions > 0) {
      AN = `QA-ACC-${TS}-L`;
      const okL = await createRegistry(AN, `Приёмка ${TS} (перенос)`);
      info(`по ${N} перенос уже применён (${before.questions} вопросов) — apply на свежем номере ${AN}: ${okL ? 'создан' : 'НЕ СОЗДАН'}`);
    }
    const repA = AN === N ? rep : (await preview(AN, 'qa.xlsx', fileQa)).data;
    const doApply = (expected = rep.file_sha256) =>
      call('coord', 'POST', `${base(AN)}/legacy/apply`, upload('qa.xlsx', fileQa, { options: JSON.stringify({ expected_sha256: expected }) }));
    const bad = await doApply('deadbeef');
    check('5.3 apply с неверным sha → 409 QA_LEGACY_CHANGED', bad.status === 409 && bad.code === 'QA_LEGACY_CHANGED', `status ${bad.status} ${bad.code}`);
    const pre = await countsOf(AN);
    const ap = await doApply();
    check('5.4 apply → 200', ap.status === 200, `status ${ap.status} ${ap.status >= 300 ? short(ap.json) : ''}`);
    const post = await countsOf(AN);
    out(`      apply (${AN}) фактически: ${JSON.stringify(ap.data)}`);
    out(`      список до/после: ${JSON.stringify(pre)} → ${JSON.stringify(post)}`);
    const cr = ap.data?.created || {};
    check('5.5 прирост вопросов = created.questions', post.questions - pre.questions === cr.questions && cr.questions > 0, `прирост ${post.questions - pre.questions}, created ${cr.questions}`);
    check('5.5b created.questions = totals.new из preview', cr.questions === repA.totals?.new, `preview(${AN}) new=${repA.totals?.new}, created=${cr.questions}, skipped_sheets=${(ap.data?.skipped_sheets || []).map((x) => `${x.sheet}: ${x.reason}`).join('; ') || '—'}`);
    const ap2 = await doApply();
    const created2 = ap2.data?.created || {};
    const zero = ap2.status === 200 && Object.values(created2).every((v) => v === 0);
    const post2 = await countsOf(AN);
    check('5.6 повторный apply → создано 0, список не изменился', zero && JSON.stringify(post2) === JSON.stringify(post), `created ${JSON.stringify(created2)}, unchanged ${ap2.data?.unchanged}; ${JSON.stringify(post2)}`);
  }

  // Уточнение по ТЗ (5 листов calc_check)
  const bufTz = readFileSync(FILE_TZ);
  const bTz = await countsOf(N);
  const pt = await preview(N, 'tz.xlsx', bufTz);
  check('5.7 preview «Уточнение по ТЗ» → 200', pt.status === 200, `status ${pt.status} ${pt.status >= 300 ? short(pt.json) : ''}`);
  out(fmtSheets(pt.data || {}));
  out(`      totals: ${JSON.stringify(pt.data?.totals)}`);
  const calc = (pt.data?.sheets || []).filter((s) => s.kind === 'calc_check');
  check('5.8 листов calc_check = 5', calc.length === 5, `calc_check: ${calc.length}, всего листов ${(pt.data?.sheets || []).length} (${(pt.data?.sheets || []).map((s) => s.kind).join(',')})`);
  const aTz = await countsOf(N);
  check('5.9 preview ТЗ ничего не пишет', JSON.stringify(bTz) === JSON.stringify(aTz), JSON.stringify(aTz));

  // 343 — только preview для номера 347
  if (existsSync(FILE_343)) {
    const b343 = await countsOf(N);
    const p343 = await preview(N, '343.xlsx', readFileSync(FILE_343));
    check('5.10 preview файла 343 для номера ' + N + ' (только preview) → 200', p343.status === 200, `status ${p343.status} ${p343.status >= 300 ? short(p343.json) : ''}`);
    out(fmtSheets(p343.data || {}));
    out(`      totals: ${JSON.stringify(p343.data?.totals)}`);
    const a343 = await countsOf(N);
    check('5.11 preview 343 ничего не пишет', JSON.stringify(b343) === JSON.stringify(a343), JSON.stringify(a343));
  } else {
    out('SKIP  5.10 файл 343 недоступен');
  }
};

// ================= main =================
const run = async (name, fn) => {
  try {
    await fn();
  } catch (e) {
    check(`${name}: исключение`, false, e.stack?.split('\n').slice(0, 3).join(' | ') || String(e));
  }
};

const main = async () => {
  out(`Приёмка «Вопросов и уточнений»  ${new Date().toISOString()}  API ${API}`);
  for (const [k, e] of Object.entries(U)) tokens[k] = await login(e);

  const N = `QA-ACC-${TS}`;
  const NB = `QA-ACC-${TS}-B`;
  const okA = await createRegistry(N, `Приёмка ${TS}`);
  const okB = await createRegistry(NB, `Приёмка ${TS} (чужой)`);
  if (okA && okB) {
    ctx.N = N;
    ctx.NB = NB;
    out(`Создана запись перечня ${N} и ${NB} (координатор, POST tender-registry)`);
  } else {
    ctx.N = '900';
    ctx.NB = '901';
    out('POST tender-registry недоступен — откат на сид-номера 900/901');
  }

  await run('Сценарий 1', scenario1);
  await run('Сценарий 2', scenario2);
  await run('Сценарий 3', scenario3);
  await run('Сценарий 4', scenario4);
  await run('Сценарий 5', scenario5);

  out(`\nИТОГ: PASS ${passes}, FAIL ${fails}`);
};

try {
  await main();
} catch (e) {
  fails += 1;
  out(`FAIL  фатально: ${e.stack || e}`);
} finally {
  mkdirSync(dirname(REPORT), { recursive: true });
  writeFileSync(REPORT, lines.join('\n') + '\n');
  writeFileSync(REPORT.replace('.txt', `-${TS}.txt`), lines.join('\n') + '\n');
}
process.exit(fails > 0 ? 1 : 0);
