package golens

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandlerMountsUIAndMiddleware(t *testing.T) {
	cfg := DefaultConfig()
	inner := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(204)
	})
	r, h := Handler(cfg, inner)
	defer r.Close()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Errorf("UI status = %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest("GET", "/", nil))
	if rec2.Code != 204 {
		t.Errorf("inner handler status = %d", rec2.Code)
	}
}

func TestHandlerFallsBackOnBadConfig(t *testing.T) {
	// Point sqlite at an unwritable path to force New to fail inside Handler.
	cfg := DefaultConfig()
	cfg.Storage.Backend = "sqlite"
	cfg.Storage.Path = "/nonexistent-dir/cannot-create.db"
	inner := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(200) })
	r, h := Handler(cfg, inner)
	defer r.Close()
	// Handler must still serve requests via the fallback registry.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Errorf("fallback status = %d", rec.Code)
	}
}

func TestVersionConstant(t *testing.T) {
	if Version == "" {
		t.Error("Version not set")
	}
}

// Handler must start the background loop so recorded metrics are not dropped.
// Moved to the root package because Handler is a root-package public symbol;
// uses only the public Snapshot API (waitForDrain reads the unexported queue
// and must stay in internal/golens).
func TestHandlerStartsRegistry(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(200) })
	r, h := Handler(DefaultConfig(), inner)
	defer r.Close()

	// Drive a few requests; without Start the queue would saturate and drop.
	for i := 0; i < 50; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s, _ := r.Snapshot("http_requests_total"); s.Value == 50 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("Handler did not start loop; requests_total != 50")
}
