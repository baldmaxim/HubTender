package handlers

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/storage"
)

// memStore — объектное хранилище в памяти (S3-путь без MinIO): байты вложений лежат по storage_key.
type memStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	failGet bool
}

func newMemStore() *memStore { return &memStore{objects: map[string][]byte{}} }

func (m *memStore) Put(_ context.Context, key, _ string, r io.Reader, _ int64) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.objects[key] = data
	m.mu.Unlock()
	return nil
}

func (m *memStore) Get(_ context.Context, key string) (io.ReadCloser, int64, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failGet {
		return nil, 0, "", fmt.Errorf("%w: boom", storage.ErrUnavailable)
	}
	data, ok := m.objects[key]
	if !ok {
		return nil, 0, "", storage.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), "", nil
}

func (m *memStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.objects, key)
	m.mu.Unlock()
	return nil
}

func (m *memStore) Ping(context.Context) error { return nil }

// Полная форма для заказчика: любой участник, все исходящие вопросы кроме снятых, группы по дате
// направления, колонки №/раздел/вопрос/ответ/решение, без внутренних полей и без побочных эффектов.
func TestTenderQAIntegration_FullForm(t *testing.T) {
	testFullForm(t, newQAFixture(t), nil)
}

// То же, но вложения лежат в хранилище по storage_key (content в БД пуст), картинка с is_external=false.
func TestTenderQAIntegration_FullFormS3Attachments(t *testing.T) {
	mem := newMemStore()
	testFullForm(t, newQAFixtureWithStore(t, storage.New(mem, "x")), mem)
}

func testFullForm(t *testing.T, f *qaFixture, mem *memStore) {
	path := f.base(f.number) + "/form"

	// Нет вопросов — всё равно 200 с заголовком и шапкой.
	f.do(f.nobody, http.MethodGet, path, nil).want(t, http.StatusForbidden)
	empty := f.do(f.bob, http.MethodGet, path, nil)
	empty.want(t, http.StatusOK)
	xf, err := excelize.OpenReader(bytes.NewReader(empty.Body.Bytes()))
	if err != nil {
		t.Fatalf("пустая форма не открывается: %v", err)
	}
	for col, want := range map[string]string{"A": "№", "B": "Раздел, шифр, лист", "C": "Вопросы участника тендера", "D": "Ответ Заказчика", "E": "Принятое решение", "F": ""} {
		if v, _ := xf.GetCellValue("Вопросы", col+"5"); v != want {
			t.Errorf("шапка пустой формы: %s5=%q, want %q", col, v, want)
		}
	}
	_ = xf.Close()

	q1 := f.readyQuestion(f.number, "Какая марка бетона плиты?", map[string]any{
		"section": "КР", "doc_cipher": "ШИФР-7", "external_note": "Пояснение заказчику", "internal_note": "СЕКРЕТ-ЗАМЕТКА", "basis": "ОСНОВАНИЕ-ТЗ",
	})
	q2 := f.readyQuestion(f.number, "Нужна ли гидроизоляция парапетов?", nil)
	q3 := f.createQuestion(f.alice, f.number, "Снятый вопрос", nil)
	q4 := f.createQuestion(f.alice, f.number, "Ещё не направленный вопрос", nil)
	in := f.createQuestion(f.alice, f.number, "Вопрос заказчика", map[string]any{"direction": "incoming"})
	f.do(f.coord, http.MethodPost, f.base(f.number)+"/questions/"+q3.ID+"/actions",
		map[string]any{"action": "withdraw", "reason": "дубль", "row_version": q3.RowVersion}).want(t, http.StatusOK)

	// Вложения: q1 — текстовые (внутреннее и внешнее), q2 — картинка с is_external=false, q4 — внешняя.
	f.upload(f.alice, f.number, "question", q1.ID, "внутренний.txt", []byte("x"), false).want(t, http.StatusCreated)
	f.upload(f.alice, f.number, "question", q1.ID, "внешний.txt", []byte("x"), true).want(t, http.StatusCreated)
	var png repository.QAAttachmentMeta
	resp := f.upload(f.alice, f.number, "question", q2.ID, "схема.png", qaTestPNG(t, color.RGBA{R: 200, A: 255}), false)
	resp.want(t, http.StatusCreated)
	resp.data(t, &png)
	if mem != nil {
		if hasContent, key := f.qaAttachmentRow(png.ID); hasContent || key == nil {
			t.Fatalf("вложение должно лежать в хранилище: content=%v key=%v", hasContent, key)
		}
	}
	f.upload(f.alice, f.number, "question", q4.ID, "схема4.png", qaTestPNG(t, color.RGBA{B: 200, A: 255}), true).want(t, http.StatusCreated)

	// Пакет с q1, q2 → отправлен 20.11.2026; q4 остаётся «Не направлено».
	f.sendPackage(f.number, f.mustPackage(f.number, []string{q1.ID, q2.ID}, false, false)).want(t, http.StatusOK)

	var card repository.QAQuestionCard
	f.do(f.alice, http.MethodGet, f.base(f.number)+"/questions/"+q1.ID, nil).data(t, &card)
	f.do(f.bob, http.MethodPatch, f.base(f.number)+"/questions/"+q1.ID+"/decision",
		map[string]any{"row_version": card.RowVersion, "decision_text": "РЕШЕНИЕ-СУ10"}).want(t, http.StatusOK)
	ans := f.base(f.number) + "/questions/" + q1.ID + "/answers"
	f.do(f.coord, http.MethodPost, ans, map[string]any{"text": "СТАРЫЙ ответ B25"}).want(t, http.StatusCreated)
	f.do(f.coord, http.MethodPost, ans, map[string]any{"text": "Актуальный ответ B30"}).want(t, http.StatusCreated)

	// Снимок состояния до запроса: статусы, пакеты, ответы, журнал, файлы.
	snapshot := func() string {
		return f.str(`SELECT
			(SELECT COALESCE(string_agg(id::text || status || row_version, ',' ORDER BY id), '') FROM public.tender_qa_questions WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_packages WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_answers WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_audit WHERE tender_number = $1)
			|| '|' || (SELECT count(*) FROM public.tender_qa_attachments WHERE tender_number = $1)`, f.number)
	}
	before := snapshot()

	resp = f.do(f.bob, http.MethodGet, path, nil)
	resp.want(t, http.StatusOK)
	if ct := resp.Header().Get("Content-Type"); ct != qaXlsxContentType {
		t.Errorf("Content-Type: %s", ct)
	}
	if cd := resp.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") ||
		!strings.Contains(cd, "%D0%92%D0%BE%D0%BF%D1%80%D0%BE%D1%81%D1%8B%20%D0%B8%20%D0%BE%D1%82%D0%B2%D0%B5%D1%82%D1%8B.xlsx") {
		t.Errorf("Content-Disposition: %s", cd)
	}
	xf, err = excelize.OpenReader(bytes.NewReader(resp.Body.Bytes()))
	if err != nil {
		t.Fatalf("форма не открывается: %v", err)
	}
	defer xf.Close()
	get := func(c string) string { v, _ := xf.GetCellValue("Вопросы", c); return v }

	if !strings.HasPrefix(get("A1"), "Вопросы по тендеру на выполнение комплекса") || !strings.HasPrefix(get("A2"), "«") ||
		!strings.HasPrefix(get("A3"), "Расположенного по адресу: ") {
		t.Errorf("заголовок: %q %q %q", get("A1"), get("A2"), get("A3"))
	}
	for i, h := range []string{"№", "Раздел, шифр, лист", "Вопросы участника тендера", "Ответ Заказчика", "Принятое решение"} {
		hc, _ := excelize.CoordinatesToCellName(i+1, 5)
		nc, _ := excelize.CoordinatesToCellName(i+1, 6)
		if get(hc) != h || get(nc) != string(rune('1'+i)) {
			t.Errorf("шапка %s=%q, нумерация %s=%q", hc, get(hc), nc, get(nc))
		}
	}
	if get("F5") != "" || get("F7") != "" {
		t.Errorf("лишняя колонка F: %q %q", get("F5"), get("F7"))
	}
	// Группа 1 «Направлено 20.11.2026»: q1, q2; группа 2 «Не направлено»: q4.
	if get("A7") != "1" || get("C7") != "Направлено 20.11.2026" {
		t.Errorf("группа 1: %q %q", get("A7"), get("C7"))
	}
	if get("A8") != "1" || get("B8") != "КР, ШИФР-7" || get("D8") != "Актуальный ответ B30" || get("E8") != "РЕШЕНИЕ-СУ10" ||
		get("C8") != "Какая марка бетона плиты?\nПояснение: Пояснение заказчику\nВложение: внутренний.txt\nВложение: внешний.txt" {
		t.Errorf("строка 8: %q %q %q %q %q", get("A8"), get("B8"), get("C8"), get("D8"), get("E8"))
	}
	if get("A9") != "2" || get("C9") != q2.Text || get("D9") != "" || get("E9") != "" {
		t.Errorf("строка 9: %q %q %q %q", get("A9"), get("C9"), get("D9"), get("E9"))
	}
	if get("A10") != "2" || get("C10") != "Не направлено" {
		t.Errorf("группа 2: %q %q", get("A10"), get("C10"))
	}
	if get("A11") != "4" || get("C11") != q4.Text || get("A12") != "" {
		t.Errorf("строка 11/12: %q %q %q", get("A11"), get("C11"), get("A12"))
	}
	// Картинки (в том числе is_external=false и из хранилища) встроены в ячейку вопроса, а не списком «Вложение».
	for _, c := range []string{"C9", "C11"} {
		if pics, err := xf.GetPictures("Вопросы", c); err != nil || len(pics) != 1 || len(pics[0].File) == 0 {
			t.Errorf("картинка в %s: %d, %v", c, len(pics), err)
		}
	}
	rows, _ := xf.GetRows("Вопросы")
	all := new(strings.Builder)
	for _, r := range rows {
		all.WriteString(strings.Join(r, "\n"))
		all.WriteString("\n")
	}
	for _, bad := range []string{"Основание", "ОСНОВАНИЕ-ТЗ", "ID строки", "СЕКРЕТ-ЗАМЕТКА", "СТАРЫЙ ответ", q3.Text, in.Text, "схема.png", "схема4.png"} {
		if strings.Contains(all.String(), bad) {
			t.Errorf("в форме лишнее %q", bad)
		}
	}

	if after := snapshot(); after != before {
		t.Fatalf("форма изменила данные:\nдо    %s\nпосле %s", before, after)
	}

	// Сбой чтения из хранилища не глотается: ошибка сервера, а не форма без картинок.
	if mem != nil {
		mem.mu.Lock()
		mem.failGet = true
		mem.mu.Unlock()
		if code := f.do(f.bob, http.MethodGet, path, nil).Code; code < 500 {
			t.Errorf("сбой хранилища: код %d, ожидался 5xx", code)
		}
	}
}
