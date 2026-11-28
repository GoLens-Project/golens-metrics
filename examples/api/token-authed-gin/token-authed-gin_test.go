package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	golens "github.com/GoLens-Project/golens-metrics"
)

// The demo token handed to newEngine by these tests.
const testToken = "s3cret"

// newTestRegistry builds an in-memory registry with the dashboard UI enabled —
// the wiring main() uses, minus the background loops.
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

// do issues a GET against h, setting the Authorization bearer header when
// token is non-empty.
func do(t *testing.T, h http.Handler, target, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// metricsPaths covers the dashboard surface: the bare dashboard path served by
// its own Gin route, MountUI sub-paths served by the catch-all, and the
// favicon route outside the /metrics subtree. Every one of them must sit
// behind the auth middleware.
var metricsPaths = []string{
	"/metrics",
	"/metrics/data?format=json",
	"/metrics/static/styles.css",
	"/favicon.ico",
}

func checkDashboard(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
	if body := w.Body.String(); !strings.Contains(body, "<title>Test Project Metrics</title>") {
		t.Errorf("dashboard body missing project title; got %.200q", body)
	}
}

func checkJSON(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var v interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Errorf("body is not valid JSON: %v; body %.200q", err, w.Body.String())
	}
}

func checkBodyNonEmpty(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Body.Len() == 0 {
		t.Error("body is empty")
	}
}

// TestMetricsRequireToken verifies the auth gate covers the bare /metrics
// route, the MountUI catch-all, and the favicon route alike.
func TestMetricsRequireToken(t *testing.T) {
	eng := newEngine(newTestRegistry(t), apiTokenAuth(testToken))

	for _, target := range metricsPaths {
		t.Run("missing token "+target, func(t *testing.T) {
			w := do(t, eng, target, "")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("GET %s: status = %d, want 401; body %.200q", target, w.Code, w.Body.String())
			}
			if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Bearer realm=`) {
				t.Errorf("WWW-Authenticate = %q, want a Bearer realm challenge", got)
			}
		})
		t.Run("wrong token "+target, func(t *testing.T) {
			w := do(t, eng, target, "not-the-token")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("GET %s: status = %d, want 401; body %.200q", target, w.Code, w.Body.String())
			}
		})
	}
}

// TestMetricsServedWithBearerToken verifies the full dashboard mount behind
// the auth gate: dashboard HTML, JSON data, static assets, and the favicon.
func TestMetricsServedWithBearerToken(t *testing.T) {
	eng := newEngine(newTestRegistry(t), apiTokenAuth(testToken))

	for _, target := range metricsPaths {
		t.Run(target, func(t *testing.T) {
			w := do(t, eng, target, testToken)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200; body %.200q", target, w.Code, w.Body.String())
			}
			switch target {
			case "/metrics":
				checkDashboard(t, w)
			case "/metrics/data?format=json":
				checkJSON(t, w)
			case "/metrics/static/styles.css", "/favicon.ico":
				checkBodyNonEmpty(t, w)
			}
		})
	}
}

// The demo application route stays public: the auth gate guards /metrics and
// the favicon only.
func TestPublicRouteOpenWithoutToken(t *testing.T) {
	eng := newEngine(newTestRegistry(t), apiTokenAuth(testToken))

	w := do(t, eng, "/", "")
	if w.Code != http.StatusOK || w.Body.String() != "hello from api-auth-gin\n" {
		t.Errorf("GET /: status = %d, body = %q; want 200 %q", w.Code, w.Body.String(), "hello from api-auth-gin\n")
	}
}
