package handlers

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/su10/hubtender/backend/internal/repository"
)

// Помощники интеграционных тестов пакетов и импорта ответов.

// readyQuestion создаёт вопрос от автора (alice) и доводит его до статуса ready силами координатора.
func (f *qaFixture) readyQuestion(number, text string, extra map[string]any) repository.QAQuestionItem {
	f.t.Helper()
	q := f.createQuestion(f.alice, number, text, extra)
	resp := f.action(f.alice, number, q.ID, "submit", "", q.RowVersion)
	resp.want(f.t, http.StatusOK)
	resp.data(f.t, &q)
	resp = f.action(f.coord, number, q.ID, "approve", "", q.RowVersion)
	resp.want(f.t, http.StatusOK)
	resp.data(f.t, &q)
	if q.Status != "ready" {
		f.t.Fatalf("вопрос не дошёл до ready: %s", q.Status)
	}
	return q
}

func (f *qaFixture) formPackage(user, number string, ids []string, notes, atts bool) qaResp {
	f.t.Helper()
	return f.do(user, http.MethodPost, f.base(number)+"/packages", map[string]any{
		"question_ids": ids, "include_notes": notes, "include_attachments": atts,
	})
}

// mustPackage формирует пакет и ожидает 201.
func (f *qaFixture) mustPackage(number string, ids []string, notes, atts bool) repository.QAPackage {
	f.t.Helper()
	resp := f.formPackage(f.coord, number, ids, notes, atts)
	resp.want(f.t, http.StatusCreated)
	var p repository.QAPackage
	resp.data(f.t, &p)
	return p
}

func (f *qaFixture) packageFile(user, number, pid string) qaResp {
	f.t.Helper()
	return f.do(user, http.MethodGet, f.base(number)+"/packages/"+pid+"/file", nil)
}

func (f *qaFixture) sendPackage(number string, p repository.QAPackage) qaResp {
	f.t.Helper()
	return f.do(f.coord, http.MethodPost, f.base(number)+"/packages/"+p.ID+"/send",
		map[string]any{"row_version": p.RowVersion, "sent_date": "2026-11-20", "outgoing_ref": "исх. 123"})
}

func (f *qaFixture) questionStatus(number, qid string) string {
	f.t.Helper()
	resp := f.do(f.coord, http.MethodGet, f.base(number)+"/questions/"+qid, nil)
	resp.want(f.t, http.StatusOK)
	var q repository.QAQuestionCard
	resp.data(f.t, &q)
	return q.Status
}

func (f *qaFixture) uploadXlsx(user, number, fileName string, data []byte) qaResp {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", fileName)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, f.base(number)+"/imports/xlsx", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Test-User", user)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return qaResp{rec}
}

func (f *qaFixture) countAnswers(number string) int {
	var n int
	f.scan(&n, `SELECT count(*) FROM public.tender_qa_answers WHERE tender_number = $1`, number)
	return n
}

func qaTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for x := 0; x < 24; x++ {
		for y := 0; y < 24; y++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
