package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// RequestLogger не должен скрывать от http.ResponseController настоящий writer:
// иначе обработчики больших файлов не смогут продлить дедлайны чтения и записи.
func TestRequestLoggerKeepsResponseController(t *testing.T) {
	var readErr, writeErr error
	h := RequestLogger(zerolog.Nop())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		readErr = rc.SetReadDeadline(time.Now().Add(time.Minute))
		writeErr = rc.SetWriteDeadline(time.Now().Add(time.Minute))
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if readErr != nil || writeErr != nil {
		t.Fatalf("SetReadDeadline: %v, SetWriteDeadline: %v", readErr, writeErr)
	}
}
