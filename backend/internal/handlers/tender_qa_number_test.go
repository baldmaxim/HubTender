package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestQANumberParam(t *testing.T) {
	cases := map[string]string{
		"/t/341":                   "341",
		"/t/%20341%20":             "341",
		"/t/12%2F3":                "12/3",
		"/t/%D0%A2-5%20%E2%84%964": "Т-5 №4",
		"/t/100%25":                "100%",
		"/t/%20":                   "",
	}
	for path, want := range cases {
		var got string
		r := chi.NewRouter()
		r.Get("/t/{number}", func(w http.ResponseWriter, req *http.Request) { got = qaNumberParam(req) })
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		if got != want {
			t.Errorf("%s: получено %q, ожидалось %q", path, got, want)
		}
	}
}
