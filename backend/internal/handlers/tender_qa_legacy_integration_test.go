package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
)

// Интеграционные тесты переноса Google Sheets (docs/TENDER_QA.md §3, §8).

func qaSHAHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func qaLegacyOptions(data []byte, applyChanges bool, dirs map[string]string) string {
	b, _ := json.Marshal(map[string]any{"expected_sha256": qaSHAHex(data), "apply_changes": applyChanges, "sheet_direction": dirs})
	return string(b)
}

func (f *qaFixture) legacyPreview(number string, file []byte) services.QALegacyPreview {
	f.t.Helper()
	resp := f.legacyPost(f.coord, number, "preview", file, "")
	resp.want(f.t, http.StatusOK)
	var out services.QALegacyPreview
	resp.data(f.t, &out)
	return out
}

func (f *qaFixture) legacyApply(number string, file []byte, applyChanges bool, dirs map[string]string) repository.QALegacyApplyResult {
	f.t.Helper()
	resp := f.legacyPost(f.coord, number, "apply", file, qaLegacyOptions(file, applyChanges, dirs))
	resp.want(f.t, http.StatusOK)
	var out repository.QALegacyApplyResult
	resp.data(f.t, &out)
	return out
}

func (f *qaFixture) str(sql string, args ...any) string {
	f.t.Helper()
	var s *string
	f.scan(&s, sql, args...)
	if s == nil {
		return "<NULL>"
	}
	return *s
}

func (f *qaFixture) legacyEnv() (qaLegacyNames, string, []byte) {
	names := newQALegacyNames()
	userA := f.qaLegacyUsers(names)
	return names, userA, qaLegacyWorkbook(f.t, names, qaLegacyOpts{Answer2: "A2"})
}

func TestTenderQALegacy_PreviewWritesNothing(t *testing.T) {
	f := newQAFixture(t)
	_, _, file := f.legacyEnv()

	before := f.tableCounts(f.number)
	p := f.legacyPreview(f.number, file)
	if after := f.tableCounts(f.number); !reflect.DeepEqual(before, after) {
		t.Fatalf("preview изменил таблицы: %v → %v", before, after)
	}
	if p.FileSHA256 != qaSHAHex(file) || p.Kind != "mixed" || len(p.Sheets) != 7 {
		t.Fatalf("preview: sha=%s kind=%s sheets=%d", p.FileSHA256, p.Kind, len(p.Sheets))
	}
	byName := map[string]services.QALegacySheetOut{}
	for _, s := range p.Sheets {
		byName[s.Sheet] = s
	}
	v := byName["Вопросы"]
	if v.Kind != "qa" || v.Direction != "outgoing" || v.HeaderRow != 4 || v.Questions != 6 || v.Answers != 2 || v.Decisions != 3 ||
		v.ContinuationRows != 1 || v.SkippedTemplateRows != 1 || v.New != 6 || v.Unchanged != 0 || v.Changed != 0 || len(v.Groups) != 2 {
		t.Errorf("Вопросы: %+v", v)
	}
	if g := v.Groups[0]; g.Index != 1 || !g.Sent || g.SentDate == nil || *g.SentDate != "2026-11-19" || g.Row != 7 {
		t.Errorf("группа 1: %+v", g)
	}
	if g := v.Groups[1]; g.Sent || g.SentDate != nil || g.Row != 12 {
		t.Errorf("группа 2: %+v", g)
	}
	if d := byName["Допвопросы"]; d.DirectionRequired || d.Direction != "incoming" || d.Questions != 1 || d.New != 1 {
		t.Errorf("Допвопросы: %+v", d)
	}
	if byName["ЭОМ, СС"].Clarifications != 4 || byName["Общестрой"].Clarifications != 5 || byName["Несоответствия СТУТУ"].Clarifications != 1 {
		t.Errorf("уточнения: %+v %+v", byName["ЭОМ, СС"], byName["Общестрой"])
	}
	tt := p.Totals
	if tt.Questions != 9 || tt.Clarifications != 10 || tt.New != 19 || tt.Unchanged != 0 || tt.Changed != 0 || tt.Disputed != len(p.Disputed) {
		t.Errorf("totals: %+v", tt)
	}
	var ambiguous int
	for _, d := range p.Disputed {
		if strings.Contains(d.Reason, "Ответственный не найден") {
			t.Errorf("«не найден» не должен попадать в сверку: %+v", d)
		}
		if strings.Contains(d.Reason, "Ответственный неоднозначен") {
			ambiguous++
		}
	}
	if ambiguous == 0 {
		t.Errorf("нет спорных строк по неоднозначным ответственным: %+v", p.Disputed)
	}
}

func TestTenderQALegacy_ApplyScenario(t *testing.T) {
	f := newQAFixture(t)
	names, userA, file := f.legacyEnv()
	n := f.number

	r1 := f.legacyApply(n, file, false, nil)
	wantC := repository.QALegacyCounts{Questions: 9, Answers: 4, Packages: 1, Clarifications: 10, Attachments: 2}
	if r1.Created != wantC || r1.Updated != (repository.QALegacyCounts{}) || r1.Unchanged != 0 || r1.LeftForReview != 0 ||
		len(r1.SkippedSheets) != 0 {
		t.Fatalf("apply 1: %+v", r1)
	}
	if got := f.str(`SELECT kind || '/' || status || '/' || (file_content IS NOT NULL OR storage_key IS NOT NULL)::text FROM public.tender_qa_sources WHERE tender_number = $1`, n); got != "legacy_qa/confirmed/true" {
		t.Errorf("источник: %s", got)
	}
	if got := f.str(`SELECT file_sha256 FROM public.tender_qa_sources WHERE tender_number = $1`, n); got != qaSHAHex(file) {
		t.Errorf("sha источника: %s", got)
	}

	// «Допвопросы» — входящие (вопросы другого подрядчика): без пакета и вне кандидатов.
	if got := f.str(`SELECT direction || '|' || status || '|' || basis || '|' || section FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Допвопросы|0|1'`, n); got != "incoming|answered|ТЗ п. 5|ЭОМ" {
		t.Errorf("Допвопросы: %s", got)
	}

	// Вопросы: статусы по §8, привязка ответственного, даты.
	status := func(key string) string {
		return f.str(`SELECT status FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = $2`, n, key)
	}
	for key, want := range map[string]string{"Вопросы|1|1": "answered", "Вопросы|1|2": "answered", "Вопросы|1|3": "sent", "Вопросы|2|4": "review"} {
		if got := status(key); got != want {
			t.Errorf("статус %s = %s, ожидался %s", key, got, want)
		}
	}
	if c := f.count(`SELECT count(*) FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_sheet = 'Вопросы' AND legacy_number IS NULL AND status = 'review'`, n); c != 2 {
		t.Errorf("вопросов без № в review: %d", c)
	}
	if got := f.str(`SELECT responsible_id::text FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|1'`, n); got != userA {
		t.Errorf("ответственный Q1 = %s, ожидался %s", got, userA)
	}
	if got := f.str(`SELECT acknowledged::text || '|' || decision_text FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|1'`, n); got != "true|Принято к сведению" {
		t.Errorf("решение Q1: %s", got)
	}
	if got := f.str(`SELECT COALESCE(responsible_name, '-') || '|' || needs_review FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|3'`, n); !strings.HasPrefix(got, names.B+" Б.Б.|") ||
		!strings.Contains(got, "Ответственный неоднозначен") || !strings.Contains(got, "Строка-продолжение R11") {
		t.Errorf("Q3: %s", got)
	}
	if got := f.str(`SELECT COALESCE(responsible_id::text, '-') || '|' || COALESCE(responsible_name, '-') || '|' || COALESCE(needs_review, '')
		FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|2|4'`, n); !strings.HasPrefix(got, "-|"+names.C+" В.В.|") || strings.Contains(got, "Ответственный") {
		t.Errorf("Q4 (не найден: имя текстом, без сверки по ответственному): %s", got)
	}
	if got := f.str(`SELECT to_char(created_at AT TIME ZONE 'Europe/Moscow', 'YYYY-MM-DD') FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|2'`, n); got != "2026-11-18" {
		t.Errorf("created_at Q2 = %s", got)
	}
	if got := f.str(`SELECT direction FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы Заказчика|0|1'`, n); got != "incoming" {
		t.Errorf("направление листа «Вопросы Заказчика»: %s", got)
	}
	if got := f.str(`SELECT count(DISTINCT seq) || '/' || min(seq) || '/' || max(seq) FROM public.tender_qa_questions WHERE tender_number = $1`, n); got != "9/1/9" {
		t.Errorf("seq: %s", got)
	}

	// Ответ Q2: дата, источник с локатором, подтвердил текущий пользователь, версия 1.
	got := f.str(`SELECT to_char(a.answer_date, 'YYYY-MM-DD') || '|' || s.locator || '|' || (a.confirmed_by = $2::uuid)::text || '|' || aq.version_no
		FROM public.tender_qa_answers a
		JOIN public.tender_qa_answer_questions aq ON aq.answer_id = a.id
		JOIN public.tender_qa_questions q ON q.id = aq.question_id
		JOIN public.tender_qa_answer_sources s ON s.answer_id = a.id
		WHERE q.tender_number = $1 AND q.legacy_key = 'Вопросы|1|2'`, n, f.coord)
	if got != "2026-11-20|Вопросы!R9|true|1" {
		t.Errorf("ответ Q2: %s", got)
	}

	// Legacy-пакет: sent, дата, без файла, form_no = № из таблицы.
	pk := f.str(`SELECT status || '|' || is_legacy::text || '|' || template_version || '|' || legacy_key || '|' || to_char(sent_date, 'YYYY-MM-DD') || '|' || (file_content IS NULL)::text || '|' || number
		FROM public.tender_qa_packages WHERE tender_number = $1`, n)
	if pk != "sent|true|legacy|Вопросы|g1|2026-11-19|true|1" {
		t.Errorf("пакет: %s", pk)
	}
	if items := f.str(`SELECT string_agg(i.form_no::text || '=' || q.legacy_number || ':' || (i.external_id ~ '^TH-[A-Z2-7]{8}$')::text, ',' ORDER BY i.form_no)
		FROM public.tender_qa_package_items i JOIN public.tender_qa_packages p ON p.id = i.package_id
		JOIN public.tender_qa_questions q ON q.id = i.question_id WHERE p.tender_number = $1`, n); items != "1=1:true,2=2:true,3=3:true" {
		t.Errorf("items пакета: %s", items)
	}

	// Картинки: колонка ответа → вложение ответа, колонка вопроса → вложение вопроса.
	if at := f.str(`SELECT string_agg(owner_type || ':' || origin || ':' || is_external::text, ',' ORDER BY origin) FROM public.tender_qa_attachments WHERE tender_number = $1`, n); at != "question:xlsx:Вопросы!F14:true,answer:xlsx:Вопросы!G9:false" {
		t.Errorf("вложения: %s", at)
	}

	// Уточнения: разделы = листы, статусы исполнения.
	for q, want := range map[string]int{
		`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1 AND kind = 'tz_edit' AND section = 'ЭОМ, СС' AND legacy_sheet = 'ЭОМ, СС'`:                                                                     4,
		`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1 AND kind = 'calc_check' AND section = 'Общестрой'`:                                                                                             5,
		`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1 AND kind = 'tz_edit' AND section = 'Несоответствия СТУ/ТУ'`:                                                                                    1,
		`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1 AND legacy_key = 'Общестрой|4' AND exec_status = 'done' AND needs_review IS NULL AND responsible_id IS NULL AND responsible_name LIKE '%В.В.'`: 1,
		`SELECT count(*) FROM public.tender_qa_clarifications WHERE tender_number = $1 AND exec_status = 'in_progress'`:                                                                                                               1,
		`SELECT count(DISTINCT seq) FROM public.tender_qa_clarifications WHERE tender_number = $1`:                                                                                                                                    10,
	} {
		if c := f.count(q, n); c != want {
			t.Errorf("%s → %d, ожидалось %d", q, c, want)
		}
	}
	if got := f.str(`SELECT details->'created'->>'questions' || '/' || (details->>'unchanged') FROM public.tender_qa_audit WHERE tender_number = $1 AND action = 'legacy.apply'`, n); got != "9/0" {
		t.Errorf("аудит legacy.apply: %s", got)
	}

	// Записанное читается штатным API (legacy-пакет без файла, ответ без даты, источник legacy_qa).
	var qs []repository.QAQuestionItem
	resp0 := f.do(f.coord, http.MethodGet, f.base(n)+"/questions", nil)
	resp0.want(t, http.StatusOK)
	resp0.data(t, &qs)
	if len(qs) != 9 {
		t.Errorf("GET questions: %d записей", len(qs))
	}
	var q2id string
	f.scan(&q2id, `SELECT id::text FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|2'`, n)
	resp0 = f.do(f.coord, http.MethodGet, f.base(n)+"/questions/"+q2id, nil)
	resp0.want(t, http.StatusOK)
	if body := resp0.Body.String(); !strings.Contains(body, "Вопросы!R9") || !strings.Contains(body, "legacy_qa") {
		t.Errorf("карточка Q2 без источника переноса: %.400s", body)
	}
	var pkgs []repository.QAPackage
	resp0 = f.do(f.coord, http.MethodGet, f.base(n)+"/packages", nil)
	resp0.want(t, http.StatusOK)
	resp0.data(t, &pkgs)
	if len(pkgs) != 1 || !pkgs[0].IsLegacy || pkgs[0].HasFile || pkgs[0].Status != "sent" {
		t.Fatalf("GET packages: %+v", pkgs)
	}
	var pk0 repository.QAPackage
	resp0 = f.do(f.coord, http.MethodGet, f.base(n)+"/packages/"+pkgs[0].ID, nil)
	resp0.want(t, http.StatusOK)
	resp0.data(t, &pk0)
	if len(pk0.Items) != 3 {
		t.Errorf("GET package: %d items", len(pk0.Items))
	}
	if code := f.do(f.coord, http.MethodGet, f.base(n)+"/packages/"+pkgs[0].ID+"/file", nil).Code; code >= 500 {
		t.Errorf("файл legacy-пакета: %d", code)
	} else {
		t.Logf("GET packages/{pid}/file у legacy-пакета: %d", code)
	}
	var cl []repository.QAClarification
	resp0 = f.do(f.coord, http.MethodGet, f.base(n)+"/clarifications", nil)
	resp0.want(t, http.StatusOK)
	resp0.data(t, &cl)
	if len(cl) != 10 {
		t.Errorf("GET clarifications: %d", len(cl))
	}

	// Источник переноса не попадает в «Загрузки».
	var imports []map[string]any
	resp := f.do(f.coord, http.MethodGet, f.base(n)+"/imports", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &imports)
	if len(imports) != 0 {
		t.Errorf("legacy-источник в списке загрузок: %v", imports)
	}

	// Исторические вопросы с ответом/отправкой не в кандидатах; перенесённые без ответа и без группы
	// «Направлено» (статус review) — не отправленные исходящие, поэтому кандидаты; готовый вопрос идёт следом.
	var cands []repository.QAQuestionItem
	resp = f.do(f.coord, http.MethodGet, f.base(n)+"/packages/candidates", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &cands)
	if len(cands) != 3 {
		t.Fatalf("кандидатов %d, ожидалось 3 (исторические review)", len(cands))
	}
	for _, c := range cands {
		if c.Status != "review" {
			t.Fatalf("кандидат со статусом %s", c.Status)
		}
	}
	ready := f.readyQuestion(n, "Новый готовый вопрос", nil)
	resp = f.do(f.coord, http.MethodGet, f.base(n)+"/packages/candidates", nil)
	resp.want(t, http.StatusOK)
	resp.data(t, &cands)
	if len(cands) != 4 || cands[3].ID != ready.ID {
		t.Fatalf("кандидаты: %+v", cands)
	}

	// Повтор того же файла — ничего не создаётся, источник переиспользуется.
	counts := f.tableCounts(n)
	r2 := f.legacyApply(n, file, false, nil)
	if r2.Created != (repository.QALegacyCounts{}) || r2.Updated != (repository.QALegacyCounts{}) || r2.Unchanged != 19 || r2.LeftForReview != 0 || r2.SourceID != r1.SourceID {
		t.Fatalf("повтор apply: %+v", r2)
	}
	after := f.tableCounts(n)
	counts[len(counts)-1]++ // аудит: запись legacy.apply
	if !reflect.DeepEqual(counts, after) {
		t.Errorf("повтор изменил таблицы: %v → %v", counts, after)
	}

	if p := f.legacyPreview(n, file); p.Totals.New != 0 || p.Totals.Changed != 0 || p.Totals.Unchanged != 19 {
		t.Errorf("preview после apply: %+v", p.Totals)
	}
}

// sheet_direction переопределяет направление, определённое парсером («Допвопросы» → outgoing).
func TestTenderQALegacy_SheetDirectionOverride(t *testing.T) {
	f := newQAFixture(t)
	_, _, file := f.legacyEnv()
	n := f.number

	r := f.legacyApply(n, file, false, map[string]string{"Допвопросы": "outgoing"})
	if r.Created.Questions != 9 || len(r.SkippedSheets) != 0 {
		t.Fatalf("apply с направлением: %+v", r)
	}
	if got := f.str(`SELECT direction FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Допвопросы|0|1'`, n); got != "outgoing" {
		t.Errorf("Допвопросы: %s", got)
	}
}

func TestTenderQALegacy_ChangedCells(t *testing.T) {
	f := newQAFixture(t)
	names, _, file1 := f.legacyEnv()
	n := f.number
	f.legacyApply(n, file1, false, nil)

	file2 := qaLegacyWorkbook(t, names, qaLegacyOpts{Answer2: "Другой ответ", Text4: "Вопрос четыре (изм.)", Basis1: "Согласно проекту ИОС2"})
	p := f.legacyPreview(n, file2)
	if p.Totals.Changed != 3 || p.Totals.Unchanged != 16 || p.Totals.New != 0 || len(p.ChangedItems) != 3 {
		t.Fatalf("preview изменённого файла: %+v / %+v", p.Totals, p.ChangedItems)
	}
	for _, it := range p.ChangedItems {
		switch it.Key {
		case "Вопросы|1|2":
			if it.Sheet != "Вопросы" || it.Row != 9 || !strings.Contains(it.What, "ответ") {
				t.Errorf("changed Q2: %+v", it)
			}
		case "Вопросы|2|4":
			if it.Row != 13 || !strings.Contains(it.What, "вопрос") {
				t.Errorf("changed Q4: %+v", it)
			}
		case "ЭОМ, СС|1":
			if it.Sheet != "ЭОМ, СС" || it.Row != 2 || !strings.Contains(it.What, "обоснование") {
				t.Errorf("changed уточнение: %+v", it)
			}
		default:
			t.Errorf("лишний changed: %+v", it)
		}
	}

	answers := func() string {
		return f.str(`SELECT string_agg(aq.version_no || '=' || a.text || ':' || (aq.supersedes_answer_id IS NOT NULL)::text, ',' ORDER BY aq.version_no)
			FROM public.tender_qa_answer_questions aq JOIN public.tender_qa_answers a ON a.id = aq.answer_id
			JOIN public.tender_qa_questions q ON q.id = aq.question_id WHERE q.tender_number = $1 AND q.legacy_key = 'Вопросы|1|2'`, n)
	}
	// Без apply_changes запись не меняется — «осталось на сверке».
	r := f.legacyApply(n, file2, false, nil)
	if r.LeftForReview != 3 || r.Updated != (repository.QALegacyCounts{}) || r.Created != (repository.QALegacyCounts{}) {
		t.Fatalf("apply без флага: %+v", r)
	}
	if got := answers(); got != "1=A2:false" {
		t.Errorf("ответы без флага: %s", got)
	}

	// Вопрос №4 «входит в пакет, сформированный в системе» — правка пропускается с причиной.
	var pid string
	f.scan(&pid, `INSERT INTO public.tender_qa_packages (tender_number, number, public_id, status, template_version)
		VALUES ($1, 99, 'TH-P-'||upper(substr(md5(random()::text), 1, 8)), 'formed', 'base-v1') RETURNING id::text`, n)
	f.exec(`INSERT INTO public.tender_qa_package_items (package_id, question_id, question_version_id, form_no, external_id, text_snapshot)
		SELECT $1::uuid, q.id, v.id, 1, 'TH-'||upper(substr(md5(random()::text), 1, 8)), v.text
		FROM public.tender_qa_questions q JOIN public.tender_qa_question_versions v ON v.question_id = q.id AND v.version_no = 1
		WHERE q.tender_number = $2 AND q.legacy_key = 'Вопросы|2|4'`, pid, n)

	r = f.legacyApply(n, file2, true, nil)
	if r.Updated.Questions != 1 || r.Updated.Answers != 1 || r.Updated.Clarifications != 1 || r.LeftForReview != 1 || len(r.SkippedItems) != 1 ||
		r.SkippedItems[0].Key != "Вопросы|2|4" || !strings.Contains(r.SkippedItems[0].Reason, "№99") {
		t.Fatalf("apply с флагом: %+v", r)
	}
	if got := answers(); got != "1=A2:false,2=Другой ответ:true" {
		t.Errorf("версии ответа: %s", got)
	}
	if got := f.str(`SELECT v.text FROM public.tender_qa_question_versions v JOIN public.tender_qa_questions q ON q.id = v.question_id
		WHERE q.tender_number = $1 AND q.legacy_key = 'Вопросы|2|4' AND v.version_no = 1`, n); got != "Вопрос четыре" {
		t.Errorf("текст Q4 изменился вопреки пакету: %s", got)
	}
	if got := status2(f, n); got != "answered|2" {
		t.Errorf("Q2 статус/row_version: %s", got)
	}
	if got := f.str(`SELECT rationale || '|' || row_version FROM public.tender_qa_clarifications WHERE tender_number = $1 AND legacy_key = 'ЭОМ, СС|1'`, n); got != "Согласно проекту ИОС2|2" {
		t.Errorf("уточнение после apply: %s", got)
	}
	// После применения Q2 и уточнение — unchanged, Q4 остаётся на сверке.
	if p := f.legacyPreview(n, file2); p.Totals.Changed != 1 || len(p.ChangedItems) != 1 || p.ChangedItems[0].Key != "Вопросы|2|4" {
		t.Errorf("preview после apply: %+v %+v", p.Totals, p.ChangedItems)
	}
	// Тот же файл ещё раз: ответ версии 3 не появляется.
	if r = f.legacyApply(n, file2, true, nil); r.Updated.Answers != 0 || r.Updated.Questions != 0 || r.Updated.Clarifications != 0 || r.LeftForReview != 1 {
		t.Errorf("повтор apply с флагом: %+v", r)
	}
	if got := answers(); got != "1=A2:false,2=Другой ответ:true" {
		t.Errorf("версии ответа после повтора: %s", got)
	}

	// Пакет №99 отменён — правка Q4 применяется: текст версии 1 и снимок в пакете обновляются.
	f.exec(`UPDATE public.tender_qa_packages SET status = 'cancelled' WHERE id = $1::uuid`, pid)
	f.exec(`UPDATE public.tender_qa_package_items SET active = false WHERE package_id = $1::uuid`, pid)
	if r = f.legacyApply(n, file2, true, nil); r.Updated.Questions != 1 || r.LeftForReview != 0 || len(r.SkippedItems) != 0 {
		t.Fatalf("apply после отмены пакета: %+v", r)
	}
	if got := f.str(`SELECT v.text || '|' || i.text_snapshot FROM public.tender_qa_question_versions v
		JOIN public.tender_qa_questions q ON q.id = v.question_id AND v.version_no = 1
		JOIN public.tender_qa_package_items i ON i.question_version_id = v.id
		WHERE q.tender_number = $1 AND q.legacy_key = 'Вопросы|2|4'`, n); got != "Вопрос четыре (изм.)|Вопрос четыре (изм.)" {
		t.Errorf("текст Q4 и снимок: %s", got)
	}
	if p := f.legacyPreview(n, file2); p.Totals.Changed != 0 || p.Totals.Unchanged != 19 {
		t.Errorf("preview в конце: %+v", p.Totals)
	}
}

func status2(f *qaFixture, n string) string {
	return f.str(`SELECT status || '|' || row_version FROM public.tender_qa_questions WHERE tender_number = $1 AND legacy_key = 'Вопросы|1|2'`, n)
}

func TestTenderQALegacy_AccessAndShaMismatch(t *testing.T) {
	f := newQAFixture(t)
	_, _, file := f.legacyEnv()
	n := f.number

	for _, user := range []string{f.alice, f.nobody, ""} {
		for _, ep := range []string{"preview", "apply"} {
			resp := f.legacyPost(user, n, ep, file, qaLegacyOptions(file, false, nil))
			if user == "" {
				if resp.Code != http.StatusUnauthorized && resp.Code != http.StatusForbidden {
					t.Errorf("аноним %s: %d", ep, resp.Code)
				}
				continue
			}
			resp.want(t, http.StatusForbidden)
			if c := resp.code(t); c != "QA_FORBIDDEN" {
				t.Errorf("%s/%s: код %s", user, ep, c)
			}
		}
	}
	if c := f.count(`SELECT count(*) FROM public.tender_qa_questions WHERE tender_number = $1`, n); c != 0 {
		t.Fatalf("после отказов записано %d вопросов", c)
	}

	other := append([]byte{}, file...)
	other[len(other)-1] ^= 0xFF
	resp := f.legacyPost(f.coord, n, "apply", file, qaLegacyOptions(other, false, nil))
	resp.want(t, http.StatusConflict)
	var body struct {
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(resp.Body.Bytes(), &body)
	if c := resp.code(t); c != "QA_LEGACY_CHANGED" || body.Detail != "Файл изменился после предпросмотра — повторите предпросмотр" {
		t.Errorf("409: %s %q", c, body.Detail)
	}
	f.legacyPost(f.coord, n, "apply", file, "").want(t, http.StatusBadRequest)
	f.legacyPost(f.coord, n, "apply", file, `{"apply_changes":true}`).want(t, http.StatusUnprocessableEntity)
	f.legacyPost(f.coord, n, "apply", file, qaLegacyOptions(file, false, map[string]string{"Допвопросы": "sideways"})).want(t, http.StatusUnprocessableEntity)
	notXlsx := []byte("это не xlsx")
	f.legacyPost(f.coord, n, "preview", notXlsx, "").want(t, http.StatusUnprocessableEntity)
	if c := f.count(`SELECT count(*) FROM public.tender_qa_questions WHERE tender_number = $1`, n); c != 0 {
		t.Fatalf("после ошибок записано %d вопросов", c)
	}
}

// Реальный образец 347 (QA_SAMPLES_DIR = корень репозитория): 29 вопросов, 25 ответов, 1 пакет sent, «Допвопросы» — входящие, 0 вопросов.
func TestTenderQALegacy_Real347(t *testing.T) {
	dir := os.Getenv("QA_SAMPLES_DIR")
	if dir == "" {
		t.Skip("QA_SAMPLES_DIR не задан")
	}
	file, err := os.ReadFile(filepath.Join(dir, "347. Лот 30 (ЛСР) Форма Вопрос-ответ.xlsx"))
	if err != nil {
		t.Skipf("образец недоступен: %v", err)
	}
	f := newQAFixture(t)
	n := f.number

	before := f.tableCounts(n)
	p := f.legacyPreview(n, file)
	if !reflect.DeepEqual(before, f.tableCounts(n)) {
		t.Fatal("preview изменил таблицы")
	}
	t.Logf("347 preview: kind=%s totals=%+v disputed=%d", p.Kind, p.Totals, len(p.Disputed))

	r := f.legacyApply(n, file, false, nil)
	t.Logf("347 apply: %+v", r)
	if r.Created.Questions != 29 || r.Created.Answers != 25 || r.Created.Packages != 1 {
		t.Errorf("347: вопросов %d, ответов %d, пакетов %d (ожидалось 29/25/1)", r.Created.Questions, r.Created.Answers, r.Created.Packages)
	}
	for _, s := range r.SkippedSheets {
		if s.Sheet == "Допвопросы" {
			t.Errorf("«Допвопросы» пропущен: %v", r.SkippedSheets)
		}
	}
	if got := f.str(`SELECT status || '|' || (SELECT count(*) FROM public.tender_qa_package_items i WHERE i.package_id = p.id) FROM public.tender_qa_packages p WHERE tender_number = $1`, n); !strings.HasPrefix(got, "sent|") {
		t.Errorf("пакет: %s", got)
	}
	if c := f.count(`SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1 AND origin = 'xlsx:Вопросы!F36' AND owner_type = 'question'`, n); c != 1 {
		t.Errorf("картинка F36: %d", c)
	}
	r2 := f.legacyApply(n, file, false, nil)
	if r2.Created != (repository.QALegacyCounts{}) || r2.Unchanged != r.Created.Questions+r.Created.Clarifications {
		t.Errorf("повтор 347: %+v", r2)
	}
	if testing.Verbose() {
		fmt.Printf("347: создано %+v\n", r.Created)
	}
}
