#!/usr/bin/env node
// Пакетный перенос старых Google-таблиц «Вопросы и уточнения» (docs/TENDER_QA.md §8).
//
//   node scripts/tender-qa/bulk-legacy.mjs --root <каталог> [--preview]      # по умолчанию, в БД ничего не пишет
//   node scripts/tender-qa/bulk-legacy.mjs --root <каталог> --apply --only 343,319 \
//        [--direction '343:Допвопросы=outgoing' ...] [--apply-changes]
//   --api-url <адрес> — переопределить TENDERHUB_API_URL из env-файла (если там старый домен)
//
// <каталог>: tz/ и qa/ (распакованные архивы, xlsx ищутся рекурсивно), out/ (создаётся).
// Адрес и учётка — из ~/.config/tenderhub-loader.env (TENDERHUB_API_URL/EMAIL/PASSWORD); значения не печатаются.
// Номер тендера — из начала имени файла (`^(\d+(?:\.\d+)?)\.`). Без зависимостей (xlsx — только для шапок
// листов direction_required в отчёте, если пакет доступен).

import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, join } from 'node:path';
import { createRequire } from 'node:module';

const PAUSE_MS = 1000;
const TIMEOUT_MS = 300_000;
const COORDINATOR_ROLES = new Set([
  'administrator', 'developer', 'director', 'general_director', 'senior_group', 'veduschiy_inzhener',
]);
const NUM_RE = /^(\d+(?:\.\d+)?)\./;
const KIND_LABEL = { tz: 'tz', qa: 'qa' };

const sleep = (ms) => new Promise((r) => { setTimeout(r, ms); });

// ─── аргументы ──────────────────────────────────────────────────────────────

const parseArgs = (argv) => {
  const a = { root: '', apply: false, only: null, directions: [], applyChanges: false, resume: false, apiUrl: '' };
  for (let i = 0; i < argv.length; i += 1) {
    const k = argv[i];
    const val = () => {
      i += 1;
      if (i >= argv.length) throw new Error(`${k}: нужен аргумент`);
      return argv[i];
    };
    if (k === '--root') a.root = val();
    else if (k === '--preview') a.apply = false;
    else if (k === '--apply') a.apply = true;
    else if (k === '--only') a.only = new Set(val().split(',').map((s) => s.trim()).filter(Boolean));
    else if (k === '--direction') a.directions.push(val());
    else if (k === '--apply-changes') a.applyChanges = true;
    else if (k === '--resume') a.resume = true;
    else if (k === '--api-url') a.apiUrl = val();
    else throw new Error(`неизвестный параметр ${k}`);
  }
  if (!a.root) throw new Error('--root <каталог с tz/ и qa/> обязателен');
  if (a.apply && !a.only) throw new Error('--apply требует --only <номера>');
  // '<номер>:<лист>=outgoing|incoming' → Map номер → {лист: направление}
  const dirs = new Map();
  for (const d of a.directions) {
    const m = /^([^:]+):(.+)=(outgoing|incoming)$/.exec(d);
    if (!m) throw new Error(`--direction: ожидается '<номер>:<лист>=outgoing|incoming', получено «${d}»`);
    const cur = dirs.get(m[1]) ?? {};
    cur[m[2]] = m[3];
    dirs.set(m[1], cur);
  }
  a.dirMap = dirs;
  return a;
};

// ─── окружение и API ────────────────────────────────────────────────────────

const loadEnv = () => {
  const text = readFileSync(join(homedir(), '.config', 'tenderhub-loader.env'), 'utf8').replace(/^﻿/, '');
  const env = {};
  for (const line of text.split(/\r?\n/)) {
    const m = /^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$/.exec(line);
    if (!m || line.trimStart().startsWith('#')) continue;
    env[m[1]] = m[2].trim().replace(/^(['"])(.*)\1$/, '$2');
  }
  for (const key of ['TENDERHUB_API_URL', 'TENDERHUB_EMAIL', 'TENDERHUB_PASSWORD']) {
    if (!env[key]) throw new Error(`в ~/.config/tenderhub-loader.env нет ключа ${key}`);
  }
  return env;
};

class Api {
  constructor(env) {
    this.base = env.TENDERHUB_API_URL.replace(/\/+$/, '');
    this.email = env.TENDERHUB_EMAIL;
    this.password = env.TENDERHUB_PASSWORD;
    this.token = null;
  }

  async request(method, path, { json, form } = {}) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), TIMEOUT_MS);
    try {
      const headers = {};
      if (this.token) headers.Authorization = `Bearer ${this.token}`;
      if (json !== undefined) headers['Content-Type'] = 'application/json';
      const res = await fetch(`${this.base}${path}`, {
        method,
        headers,
        body: json !== undefined ? JSON.stringify(json) : form,
        signal: ctrl.signal,
      });
      const text = await res.text();
      let body = null;
      try { body = text ? JSON.parse(text) : null; } catch { body = null; }
      return { status: res.status, body, text: body ? '' : text.slice(0, 300) };
    } catch (err) {
      return { status: 0, body: null, text: `сеть: ${err.message}` };
    } finally {
      clearTimeout(timer);
    }
  }

  async login() {
    const r = await this.request('POST', '/api/v1/auth/login', { json: { email: this.email, password: this.password } });
    if (r.status !== 200 || !r.body?.access_token) throw new Error(`вход не выполнен (HTTP ${r.status})`);
    this.token = r.body.access_token;
  }

  async me() {
    const r = await this.request('GET', '/api/v1/me');
    if (r.status !== 200) throw new Error(`GET /me: HTTP ${r.status}`);
    return r.body?.data ?? r.body;
  }
}

// ─── файлы ──────────────────────────────────────────────────────────────────

const walk = (dir) => {
  const out = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) out.push(...walk(p));
    else if (e.isFile() && /\.xlsx$/i.test(e.name)) out.push(p);
  }
  return out;
};

/** Список файлов: [{kind, path, name, number|null, base}], base — имя json в out/. */
const collectFiles = (root) => {
  const files = [];
  for (const kind of ['tz', 'qa']) {
    const dir = join(root, kind);
    if (!existsSync(dir)) continue;
    for (const path of walk(dir).sort((a, b) => a.localeCompare(b, 'ru'))) {
      const name = basename(path);
      const m = NUM_RE.exec(name);
      files.push({ kind: KIND_LABEL[kind], path, name, number: m ? m[1] : null, base: '' });
    }
  }
  const seen = new Map();
  for (const f of files) {
    if (!f.number) continue;
    const key = `${f.number}-${f.kind}`;
    const n = (seen.get(key) ?? 0) + 1;
    seen.set(key, n);
    f.base = n === 1 ? key : `${key}-${n}`;
  }
  return files;
};

const uploadForm = (path, name, options) => {
  const form = new FormData();
  form.append('file', new Blob([readFileSync(path)]), name);
  if (options !== undefined) form.append('options', JSON.stringify(options));
  return form;
};

const previewFile = async (api, f) => {
  for (let attempt = 1; ; attempt += 1) {
    const r = await api.request('POST', `/api/v1/tender-qa/${encodeURIComponent(f.number)}/legacy/preview`, {
      form: uploadForm(f.path, f.name),
    });
    if ((r.status === 0 || r.status >= 500) && attempt < 3) {
      await sleep(3000 * attempt);
      continue;
    }
    return r;
  }
};

const errText = (r) => {
  const b = r.body;
  const detail = b?.detail ?? b?.message ?? b?.title ?? r.text ?? '';
  const code = b?.code ?? b?.error?.code ?? '';
  return `HTTP ${r.status}${code ? ` ${code}` : ''}${detail ? ` — ${String(detail).slice(0, 200)}` : ''}`;
};

// ─── отчёт ──────────────────────────────────────────────────────────────────

/** Причина спорной строки без ФИО и номеров: «…» → «…», числа → N. */
const normalizeReason = (reason) => String(reason ?? '')
  .replace(/«[^»]*»/g, '«…»')
  .replace(/"[^"]*"/g, '"…"')
  .replace(/\bR\d+\b/g, 'R#')
  .replace(/№\s*\d+/g, '№N')
  .replace(/\d+/g, 'N')
  .replace(/\s+/g, ' ')
  .trim();

const mdCell = (s) => String(s ?? '').replace(/\|/g, '\\|').replace(/\n/g, ' ');

const loadXlsxLib = () => {
  try {
    return createRequire(import.meta.url)('xlsx');
  } catch {
    return null;
  }
};

/** Тексты шапки (строки header_row-1..header_row+1) листа — только для direction_required. */
const readHeaderCells = (XLSX, path, sheet, headerRow) => {
  if (!XLSX) return '(пакет xlsx недоступен)';
  try {
    const wb = XLSX.readFile(path, { sheets: sheet, sheetRows: Math.max(headerRow + 2, 12), cellStyles: false });
    const ws = wb.Sheets[sheet];
    if (!ws) return '(лист не прочитан)';
    const rows = XLSX.utils.sheet_to_json(ws, { header: 1, raw: false, defval: '' });
    const cells = [];
    for (const r of [headerRow - 1, headerRow, headerRow + 1]) {
      for (const c of rows[r - 1] ?? []) {
        const t = String(c).replace(/\s+/g, ' ').trim();
        if (t && !cells.includes(t) && /вопрос|ответ|решен|заказчик|участник/i.test(t)) cells.push(t.slice(0, 80));
      }
    }
    return cells.length ? cells.join(' / ') : '(в шапке нет колонок «вопрос/ответ»)';
  } catch (err) {
    return `(ошибка чтения: ${err.message})`;
  }
};

const buildReport = (entries, unnumbered, XLSX) => {
  const L = [];
  const ok = entries.filter((e) => e.report);
  const missing = entries.filter((e) => !e.report && e.status === 404);
  const failed = entries.filter((e) => !e.report && e.status !== 404);
  const sum = (k) => ok.reduce((s, e) => s + (e.report.totals?.[k] ?? 0), 0);

  L.push('# Предпросмотр переноса Google-таблиц (в БД ничего не записано)', '');
  L.push(`Файлов с номером: ${entries.length} (tz: ${entries.filter((e) => e.kind === 'tz').length}, qa: ${entries.filter((e) => e.kind === 'qa').length}); без номера: ${unnumbered.length}.`);
  L.push(`Разобрано: ${ok.length}; номера нет в портале: ${missing.length}; ошибки: ${failed.length}.`, '');

  L.push('## Итоги', '');
  L.push(`Вопросов ${sum('questions')}, ответов ${sum('answers')}, решений ${sum('decisions')}, уточнений ${sum('clarifications')}; new ${sum('new')}, unchanged ${sum('unchanged')}, changed ${sum('changed')}; спорных строк ${sum('disputed')}; пустых шаблонных ${sum('skipped_template_rows')}; строк-продолжений ${sum('continuation_rows')}.`, '');

  L.push('## По файлам', '');
  L.push('| № | Файл | Вид | Листы (тип/напр./dir_req) | Вопр. | Отв. | Реш. | Уточн. | Групп «Направлено» | new | unchanged | changed | Спорных |');
  L.push('|---|---|---|---|---|---|---|---|---|---|---|---|---|');
  for (const e of ok) {
    const t = e.report.totals ?? {};
    const sheets = (e.report.sheets ?? [])
      .map((s) => `${s.sheet}: ${s.kind}/${s.direction || '—'}/${s.direction_required ? 'ДА' : 'нет'}`)
      .join('; ');
    const sent = (e.report.sheets ?? []).reduce((n, s) => n + (s.groups ?? []).filter((g) => g.sent).length, 0);
    L.push(`| ${e.number} | ${mdCell(e.name)} | ${e.kind}/${e.report.kind} | ${mdCell(sheets)} | ${t.questions ?? 0} | ${t.answers ?? 0} | ${t.decisions ?? 0} | ${t.clarifications ?? 0} | ${sent} | ${t.new ?? 0} | ${t.unchanged ?? 0} | ${t.changed ?? 0} | ${t.disputed ?? 0} |`);
  }
  L.push('');

  L.push('## Листы direction_required', '');
  const dirRows = [];
  for (const e of ok) {
    for (const s of e.report.sheets ?? []) {
      if (!s.direction_required) continue;
      dirRows.push(`| ${e.number} | ${mdCell(e.name)} | ${mdCell(s.sheet)} | ${s.questions ?? 0} | ${mdCell(readHeaderCells(XLSX, e.path, s.sheet, s.header_row ?? 1))} |`);
    }
  }
  if (dirRows.length) {
    L.push('| № | Файл | Лист | Вопросов | Колонки шапки (вопрос/ответ) |', '|---|---|---|---|---|', ...dirRows);
  } else L.push('Нет.');
  L.push('');

  L.push('## Причины спорных строк (без ФИО)', '');
  const reasons = new Map();
  for (const e of ok) {
    for (const d of e.report.disputed ?? []) {
      // склеенные причины («a; b; b») делим на части и считаем каждую часть строки один раз
      const parts = new Set(String(d.reason ?? '').split(/;\s*/).map(normalizeReason).filter(Boolean));
      for (const key of parts) reasons.set(key, (reasons.get(key) ?? 0) + 1);
    }
  }
  if (reasons.size) {
    L.push('| Причина | Число |', '|---|---|');
    for (const [k, n] of [...reasons].sort((a, b) => b[1] - a[1])) L.push(`| ${mdCell(k)} | ${n} |`);
  } else L.push('Нет.');
  L.push('');

  L.push('## Номер тендера не распознан', '');
  if (unnumbered.length) for (const f of unnumbered) L.push(`- [${f.kind}] ${f.name}`);
  else L.push('Нет.');
  L.push('');

  L.push('## Номера нет в портале (404)', '');
  if (missing.length) for (const e of missing) L.push(`- ${e.number}: [${e.kind}] ${e.name}`);
  else L.push('Нет.');
  L.push('');

  L.push('## Файлы-ошибки', '');
  if (failed.length) for (const e of failed) L.push(`- ${e.number}: [${e.kind}] ${e.name} — ${e.error}`);
  else L.push('Нет.');
  L.push('');
  return L.join('\n');
};

// ─── режимы ─────────────────────────────────────────────────────────────────

const runPreview = async (api, args, files, outDir) => {
  const unnumbered = files.filter((f) => !f.number);
  const entries = [];
  let first = true;
  for (const f of files.filter((x) => x.number)) {
    if (args.only && !args.only.has(f.number)) continue;
    const jsonPath = join(outDir, `${f.base}.json`);
    const errPath = join(outDir, `${f.base}.err.json`);
    let entry = { ...f };
    if (args.resume && existsSync(jsonPath)) {
      entry.report = JSON.parse(readFileSync(jsonPath, 'utf8'));
    } else {
      if (!first) await sleep(PAUSE_MS);
      first = false;
      const r = await previewFile(api, f);
      if (r.status === 200) {
        const data = r.body?.data ?? r.body;
        writeFileSync(jsonPath, JSON.stringify(data, null, 2));
        entry.report = data;
      } else {
        entry.status = r.status;
        entry.error = r.status === 404 ? 'номера нет в портале' : errText(r);
        writeFileSync(errPath, JSON.stringify({ status: r.status, body: r.body, text: r.text }, null, 2));
      }
    }
    console.log(`${f.number} [${f.kind}] ${entry.report ? 'ok' : entry.error}`);
    entries.push(entry);
  }
  const report = buildReport(entries, unnumbered, loadXlsxLib());
  writeFileSync(join(outDir, 'report.md'), report);
  console.log(`отчёт: ${join(outDir, 'report.md')}`);
};

const runApply = async (api, args, files, outDir) => {
  for (const f of files.filter((x) => x.number && args.only.has(x.number))) {
    const pv = await previewFile(api, f);
    if (pv.status !== 200) {
      console.log(`${f.number} [${f.kind}] предпросмотр: ${pv.status === 404 ? 'номера нет в портале' : errText(pv)}`);
      continue;
    }
    const data = pv.body?.data ?? pv.body;
    const options = { expected_sha256: data.file_sha256 };
    if (args.applyChanges) options.apply_changes = true;
    const dir = args.dirMap.get(f.number);
    if (dir) options.sheet_direction = dir;
    await sleep(PAUSE_MS);
    const r = await api.request('POST', `/api/v1/tender-qa/${encodeURIComponent(f.number)}/legacy/apply`, {
      form: uploadForm(f.path, f.name, options),
    });
    writeFileSync(join(outDir, `${f.base}-apply.json`), JSON.stringify({ status: r.status, body: r.body, text: r.text }, null, 2));
    console.log(`${f.number} [${f.kind}] apply: ${r.status === 200 ? 'ok' : errText(r)}`);
    await sleep(PAUSE_MS);
  }
};

const main = async () => {
  const args = parseArgs(process.argv.slice(2));
  const outDir = join(args.root, 'out');
  mkdirSync(outDir, { recursive: true });
  const files = collectFiles(args.root);
  const env = loadEnv();
  if (args.apiUrl) env.TENDERHUB_API_URL = args.apiUrl; // адрес из файла может быть устаревшим
  const api = new Api(env);
  await api.login();
  const me = await api.me();
  if (!COORDINATOR_ROLES.has(me?.role_code)) {
    throw new Error(`роль «${me?.role_code}» не координаторская — остановка`);
  }
  console.log(`вход выполнен, роль: ${me.role_code}; файлов: ${files.length}`);
  if (args.apply) await runApply(api, args, files, outDir);
  else await runPreview(api, args, files, outDir);
};

main().catch((err) => {
  console.error(`ошибка: ${err.message}`);
  process.exit(1);
});
