package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	golens "github.com/GoLens-Project/golens-metrics"
)

// newTestRegistry builds an in-memory registry with the dashboard UI enabled —
// the wiring main() uses, minus the background loops (Close suffices without
// Start; every dashboard handler reads state directly).
func newTestRegistry(t *testing.T) *golens.Registry {
	t.Helper()
	cfg := golens.DefaultConfig()
	cfg.ProjectName = "Test Project"
	reg, err := golens.New(cfg)
	if err != nil {
		t.Fatalf("golens.New: %v", err)
	}
	t.Cleanup(func() { _ = reg.Close() })
	return reg
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func checkJSONBody(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var v interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Errorf("body is not valid JSON: %v; body %.200q", err, w.Body.String())
	}
}

// TestDashboardRoutedThroughNoRoute pins the MountUI fall-through wiring. The
// whole dashboard is served by a MountUI mux behind Gin's NoRoute handler, and
// Gin pre-sets the response status to 404 before NoRoute handlers run (see
// serveError in gin's router). The dashboard/JSON/hooks handlers stream their
// bodies without an explicit WriteHeader, so those cases must come back 200 —
// a 404 there means the NoRoute status reset regressed. The static and favicon
// cases survive a reset removal (http.ServeContent and the FileServer set
// their own explicit 200); they pin the fall-through routing itself. The 404
// cases prove neither the reset nor the fall-through swallows the mux's
// explicit error statuses.
func TestDashboardRoutedThroughNoRoute(t *testing.T) {
	eng := newEngine(newTestRegistry(t))

	tests := []struct {
		name   string
		target string
		want   int
		check  func(t *testing.T, w *httptest.ResponseRecorder)
	}{
		{
			name:   "dashboard html",
			target: "/metrics",
			want:   http.StatusOK,
			check: func(t *testing.T, w *httptest.ResponseRecorder) {
				t.Helper()
				if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
				}
				if body := w.Body.String(); !strings.Contains(body, "<title>Test Project Metrics</title>") {
					t.Errorf("dashboard body missing project title; got %.200q", body)
				}
			},
		},
		{name: "data json snapshot", target: "/metrics/data?format=json", want: http.StatusOK, check: checkJSONBody},
		{name: "data json single metric", target: "/metrics/data?format=json&metric=http_requests_total", want: http.StatusOK, check: checkJSONBody},
		{name: "data unknown metric stays 404", target: "/metrics/data?format=json&metric=does-not-exist", want: http.StatusNotFound},
		{name: "hooks json", target: "/metrics/hooks?format=json", want: http.StatusOK, check: checkJSONBody},
		{name: "static asset", target: "/metrics/static/styles.css", want: http.StatusOK},
		{
			name:   "favicon outside metrics subtree",
			target: "/favicon.ico",
			want:   http.StatusOK,
			check: func(t *testing.T, w *httptest.ResponseRecorder) {
				t.Helper()
				if w.Body.Len() == 0 {
					t.Error("favicon body is empty")
				}
			},
		},
		{name: "unknown path stays 404", target: "/definitely-not-a-route", want: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(t, eng, http.MethodGet, tt.target)
			if w.Code != tt.want {
				t.Fatalf("GET %s: status = %d, want %d; body %.200q", tt.target, w.Code, tt.want, w.Body.String())
			}
			if tt.check != nil {
				tt.check(t, w)
			}
		})
	}
}

// Gin's own routes must still win over the NoRoute fallback that carries the
// dashboard mux.
func TestAppRoutesTakePrecedence(t *testing.T) {
	eng := newEngine(newTestRegistry(t))

	if w := do(t, eng, http.MethodGet, "/"); w.Code != http.StatusOK || w.Body.String() != "hello from gin\n" {
		t.Errorf("GET /: status = %d, body = %q; want 200 %q", w.Code, w.Body.String(), "hello from gin\n")
	}
	if w := do(t, eng, http.MethodGet, "/order"); w.Code != http.StatusCreated {
		t.Errorf("GET /order: status = %d, body %.200q; want 201", w.Code, w.Body.String())
	}
}
