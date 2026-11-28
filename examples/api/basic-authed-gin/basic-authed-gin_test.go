package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	golens "github.com/GoLens-Project/golens-metrics"
)

// Credentials hardcoded by newEngine (the demo's own basic auth).
const (
	testUser = "test"
	testPass = "testpw"
)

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

// do issues a request against h, attaching basic-auth credentials when
// user/pass are both non-empty.
func do(t *testing.T, h http.Handler, target, user, pass string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if user != "" || pass != "" {
		req.SetBasicAuth(user, pass)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// metricsPaths covers the dashboard surface: the bare dashboard path served by
// its own Gin route, MountUI sub-paths served by the catch-all, and the
// favicon route outside the /metrics subtree. Every one of them must sit
// behind the application's auth middleware.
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

// TestMetricsRequireBasicAuth verifies the auth gate covers the bare /metrics
// route, the MountUI catch-all, and the favicon route alike.
func TestMetricsRequireBasicAuth(t *testing.T) {
	eng := newEngine(newTestRegistry(t))

	tests := []struct {
		name string
		user string
		pass string
	}{
		{name: "no credentials", user: "", pass: ""},
		{name: "wrong user", user: "admin", pass: testPass},
		{name: "wrong password", user: testUser, pass: "nope"},
	}
	for _, tt := range tests {
		for _, target := range metricsPaths {
			t.Run(tt.name+" "+target, func(t *testing.T) {
				w := do(t, eng, target, tt.user, tt.pass)
				if w.Code != http.StatusUnauthorized {
					t.Fatalf("GET %s (user=%q pass=%q): status = %d, want 401; body %.200q",
						target, tt.user, tt.pass, w.Code, w.Body.String())
				}
				if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Basic realm=`) {
					t.Errorf("WWW-Authenticate = %q, want a Basic realm challenge", got)
				}
			})
		}
	}
}

// TestMetricsServedWithValidCreds verifies the full dashboard mount behind the
// auth gate: dashboard HTML, JSON data, static assets, and the favicon.
func TestMetricsServedWithValidCreds(t *testing.T) {
	eng := newEngine(newTestRegistry(t))

	for _, target := range metricsPaths {
		t.Run(target, func(t *testing.T) {
			w := do(t, eng, target, testUser, testPass)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200; body %.200q", target, w.Code, w.Body.String())
			}
			switch target {
			case "/metrics":
				checkDashboard(t, w)
			case "/metrics/data?format=json":
				checkJSON(t, w)
			case "/metrics/static/styles.css":
				if w.Body.Len() == 0 {
					t.Error("static asset body is empty")
				}
			case "/favicon.ico":
				if w.Body.Len() == 0 {
					t.Error("favicon body is empty")
				}
			}
		})
	}
}

// The demo application route stays public: the auth gate guards /metrics and
// the favicon only.
func TestPublicRouteOpenWithoutAuth(t *testing.T) {
	eng := newEngine(newTestRegistry(t))

	w := do(t, eng, "/", "", "")
	if w.Code != http.StatusOK || w.Body.String() != "hello from authed-gin\n" {
		t.Errorf("GET /: status = %d, body = %q; want 200 %q", w.Code, w.Body.String(), "hello from authed-gin\n")
	}
}
