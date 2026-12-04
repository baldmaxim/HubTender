package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/su10/hubtender/backend/internal/repository"
	"github.com/su10/hubtender/backend/internal/services"
)

type stubTenderBsmSvc struct {
	err   error
	items []repository.TenderBsmItem
}

func (s *stubTenderBsmSvc) List(context.Context, string) ([]repository.TenderBsmItem, error) {
	return s.items, s.err
}

func (s *stubTenderBsmSvc) Refresh(context.Context, string, services.TenderBsmRefreshInput) (*repository.TenderBsmRefreshResult, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &repository.TenderBsmRefreshResult{Added: 1}, nil
}

func (s *stubTenderBsmSvc) Import(context.Context, string, services.TenderBsmImportInput) (*repository.TenderBsmImportResult, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &repository.TenderBsmImportResult{Added: 1, Skipped: 2}, nil
}

func (s *stubTenderBsmSvc) Create(context.Context, string, services.TenderBsmCreateInput) (*repository.TenderBsmItem, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &repository.TenderBsmItem{ID: "x", Name: "n"}, nil
}

func (s *stubTenderBsmSvc) Update(context.Context, string, string, services.TenderBsmUpdateInput) (*repository.TenderBsmItem, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &repository.TenderBsmItem{ID: "x", Name: "n"}, nil
}

func (s *stubTenderBsmSvc) Delete(context.Context, string, []string) (int, error) {
	return 2, s.err
}

func (s *stubTenderBsmSvc) KPLinks(context.Context, services.QAPrincipal, string) ([]services.TenderBsmKPLink, error) {
	return nil, s.err
}

const bsmTestTender = "11111111-1111-1111-1111-111111111111"

func bsmDo(t *testing.T, svc *stubTenderBsmSvc, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewTenderBsmHandler(svc)
	r := chi.NewRouter()
	r.Get("/api/v1/tenders/{id}/bsm", h.List)
	r.Post("/api/v1/tenders/{id}/bsm/refresh", h.Refresh)
	r.Post("/api/v1/tenders/{id}/bsm/import", h.Import)
	r.Post("/api/v1/tenders/{id}/bsm/items", h.CreateItem)
	r.Patch("/api/v1/tenders/{id}/bsm/items/{itemId}", h.UpdateItem)
	r.Post("/api/v1/tenders/{id}/bsm/items/delete", h.DeleteItems)
	r.Post("/api/v1/tenders/{id}/bsm/kp-links", h.KPLinks)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestTenderBsmHandler_ListEmptyIsArrayNotNull(t *testing.T) {
	w := bsmDo(t, &stubTenderBsmSvc{}, "GET", "/api/v1/tenders/"+bsmTestTender+"/bsm", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"data":{"items":[]}}` {
		t.Fatalf("status/body = %d %s", w.Code, w.Body.String())
	}
}

func TestTenderBsmHandler_StatusCodes(t *testing.T) {
	base := "/api/v1/tenders/" + bsmTestTender + "/bsm"
	cases := []struct {
		name   string
		svcErr error
		method string
		path   string
		body   string
		want   int
	}{
		{"create 201", nil, "POST", base + "/items", `{"name":"a","unit_code":"шт","price_per_unit":1}`, 201},
		{"update 200", nil, "PATCH", base + "/items/" + bsmTestTender, `{"name":"a"}`, 200},
		{"delete 200", nil, "POST", base + "/items/delete", `{"ids":["` + bsmTestTender + `"]}`, 200},
		{"refresh 200", nil, "POST", base + "/refresh", `{"cost_category_id":"` + bsmTestTender + `"}`, 200},
		{"refresh битый JSON", nil, "POST", base + "/refresh", `{`, 400},
		{"refresh пустое тело — решает валидатор", &services.TenderBsmValidationError{Message: "Выберите затрату"}, "POST", base + "/refresh", ``, 400},
		{"import 200", nil, "POST", base + "/import", `{"rows":[{"name":"a","unit_code":"шт","price_per_unit":1,"quote_link":""}]}`, 200},
		{"import битый JSON", nil, "POST", base + "/import", `{`, 400},
		{"import валидация", &services.TenderBsmValidationError{Message: "Строка 1: Цена не может быть отрицательной"}, "POST", base + "/import", `{"rows":[]}`, 400},
		{"import затрата не найдена", fmt.Errorf("w: %w", repository.ErrTenderBsmCostNotFound), "POST", base + "/import", `{"rows":[]}`, 400},
		{"import тендер не найден", fmt.Errorf("w: %w", repository.ErrTenderBsmTenderNotFound), "POST", base + "/import", `{"rows":[]}`, 404},
		{"update kp_file_id null", nil, "PATCH", base + "/items/" + bsmTestTender, `{"kp_file_id":null}`, 200},
		{"update kp_file_id не строка", nil, "PATCH", base + "/items/" + bsmTestTender, `{"kp_file_id":5}`, 400},
		{"update файл КП чужого тендера", fmt.Errorf("w: %w", repository.ErrTenderBsmKPFileNotInTender), "PATCH", base + "/items/" + bsmTestTender, `{"kp_file_id":"` + bsmTestTender + `"}`, 400},
		{"kp-links без входа", nil, "POST", base + "/kp-links", ``, 401},
		{"kp-links плохой id тендера", nil, "POST", "/api/v1/tenders/zzz/bsm/kp-links", ``, 400},
		{"плохой id тендера", nil, "GET", "/api/v1/tenders/zzz/bsm", ``, 400},
		{"плохой id строки", nil, "PATCH", base + "/items/zzz", `{"name":"a"}`, 400},
		{"битый JSON", nil, "POST", base + "/items", `{`, 400},
		{"валидация", &services.TenderBsmValidationError{Message: "Наименование не может быть пустым"}, "POST", base + "/items", `{}`, 400},
		{"затрата не найдена", fmt.Errorf("w: %w", repository.ErrTenderBsmCostNotFound), "POST", base + "/items", `{}`, 400},
		{"тендер не найден", fmt.Errorf("w: %w", repository.ErrTenderBsmTenderNotFound), "GET", base, ``, 404},
		{"строка не найдена", fmt.Errorf("w: %w", repository.ErrTenderBsmItemNotFound), "PATCH", base + "/items/" + bsmTestTender, `{"name":"a"}`, 404},
		{"прочее 500", fmt.Errorf("boom"), "POST", base + "/refresh", `{"cost_category_id":"` + bsmTestTender + `"}`, 500},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := bsmDo(t, &stubTenderBsmSvc{err: c.svcErr}, c.method, c.path, c.body)
			if w.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, c.want, w.Body.String())
			}
		})
	}
}

func TestTenderBsmHandler_ImportBodyShape(t *testing.T) {
	w := bsmDo(t, &stubTenderBsmSvc{}, "POST", "/api/v1/tenders/"+bsmTestTender+"/bsm/import", `{"rows":[]}`)
	want := `{"data":{"items":[],"added":1,"updated":0,"unchanged":0,"skipped":2,"duplicates":0}}`
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("status/body = %d %s", w.Code, w.Body.String())
	}
}
