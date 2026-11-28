package golens

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// embedRequest mounts the full UI (so the embed route shares MountUI's wrap)
// and performs a GET against /metrics/embed/{kind}/{id}.
func embedRequest(r *Registry, kind, id string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	r.MountUI(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics/embed/"+kind+"/"+id, nil))
	return rec
}

// serveEmbedOnly mounts the raw embed handler on a bare mux, mimicking a
// custom router that brings its own middleware via EmbedHTTPHandler().
func serveEmbedOnly(r *Registry, kind, id string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle("/metrics/embed/"+kind+"/"+id, r.EmbedHTTPHandler())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics/embed/"+kind+"/"+id, nil))
	return rec
}

// startAndServeEmbed starts the registry (needed for snapshots/polls), waits
// for ingestion to drain so recorded metrics are visible, and serves an embed
// request through MountUI.
func startAndServeEmbed(t *testing.T, r *Registry, kind, id string) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r.Start(ctx)
	t.Cleanup(func() { cancel(); r.Close() })
	waitForDrain(r)
	return embedRequest(r, kind, id)
}

func TestEmbedSectionRendersItsSubtree(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(
		DashboardSection{ID: "ops", Name: "Ops", Items: []DashboardSectionItem{{ID: BlockInternals}}},
		DashboardSection{ID: "nested", Name: "Nested", Parent: "ops", Items: []DashboardSectionItem{{ID: BlockAllMetrics}}},
		DashboardSection{ID: "other", Name: "Other", Items: []DashboardSectionItem{{ID: BlockHistogram}}},
	)
	rec := startAndServeEmbed(t, r, "section", "ops")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed section status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	// The requested section and its nested child render...
	if !strings.Contains(body, `data-section="ops"`) {
		t.Error("embedded section missing its root band")
	}
	if !strings.Contains(body, `data-section="nested"`) {
		t.Error("embedded section missing its nested child band")
	}
	if !strings.Contains(body, `data-block="internals"`) {
		t.Error("embedded section missing its root block")
	}
	if !strings.Contains(body, `data-block="all-metrics"`) {
		t.Error("embedded section missing its nested block")
	}
	// ...but not the unrelated section.
	if strings.Contains(body, `data-section="other"`) || strings.Contains(body, `data-block="histogram"`) {
		t.Error("unrelated section leaked into the embed")
	}
}

func TestEmbedSectionHonorsTimeframeOverride(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(
		DashboardSection{ID: "main", Items: []DashboardSectionItem{{ID: BlockAllMetrics}}, Timeframe: "5m"},
	)
	rec := startAndServeEmbed(t, r, "section", "main")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed section status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"timeframe":"5m"`) {
		t.Error("client bootstrap missing the section timeframe override")
	}
	band := markupWindow(body, `data-section="main"`, "</select>")
	if !strings.Contains(band, `<option value="5m" selected>`) {
		t.Error("section timeframe override not preselected in its band select")
	}
}

func TestEmbedUnknownSection404(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	rec := startAndServeEmbed(t, r, "section", "no-such-section")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown section embed status = %d, want 404", rec.Code)
	}
}

func TestEmbedUnknownKind404(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	rec := startAndServeEmbed(t, r, "not-a-kind", "anything")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown kind embed status = %d, want 404", rec.Code)
	}
}

func TestEmbedChartRendersOnePanel(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.Register("queue_depth", GaugeType, "queue depth", nil, nil, 0, 0)
	r.Record("queue_depth", 7)

	doc := `{"version":1,"panels":[{"id":"p1","metric":"queue_depth","chart_type":"bars","size":"2x2"}],"order":{}}`
	if rec := configRequest(r.dashboardConfigHandler(), http.MethodPut, doc); rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body %s", rec.Code, rec.Body.String())
	}

	rec := startAndServeEmbed(t, r, "chart", "p1")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed chart status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	// The panel's metric renders as the single all-metrics card...
	if !strings.Contains(body, "queue_depth") {
		t.Error("panel metric missing from the embed")
	}
	// ...honoring the panel's saved size span.
	if !strings.Contains(body, `card-2x2`) {
		t.Error("panel saved size not applied to the card")
	}
}

func TestEmbedUnknownPanel404(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	rec := startAndServeEmbed(t, r, "chart", "no-such-panel")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown panel embed status = %d, want 404", rec.Code)
	}
}

func TestEmbedBlockRendersOneItemBand(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	rec := startAndServeEmbed(t, r, "block", BlockHistogram)
	if rec.Code != http.StatusOK {
		t.Fatalf("embed block status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	if !strings.Contains(body, `data-section="embed-block"`) {
		t.Error("embed block missing its synthesized band")
	}
	if !strings.Contains(body, `data-name="Histogram Time-Series"`) {
		t.Error("embed block missing its display name")
	}
	if !strings.Contains(body, `data-block="histogram"`) {
		t.Error("embed block missing its block")
	}
	// A synthesized band carries just one item.
	if strings.Contains(body, `data-block="internals"`) || strings.Contains(body, `data-block="all-metrics"`) {
		t.Error("embed block rendered more than its single item")
	}
}

func TestEmbedUnknownBlock404(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	rec := startAndServeEmbed(t, r, "block", "no-such-block")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown block embed status = %d, want 404", rec.Code)
	}
}

func TestEmbedDocumentIsAirGappedAndLocal(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(DashboardSection{ID: "s", Items: []DashboardSectionItem{{ID: BlockInternals}}})
	rec := startAndServeEmbed(t, r, "section", "s")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed status = %d", rec.Code)
	}
	body := rec.Body.String()

	// Only same-origin vendored assets are referenced...
	for _, asset := range []string{
		"/metrics/static/styles.css",
		"/metrics/static/htmx.min.js",
		"/metrics/static/common.js",
		"/metrics/static/dashboard.js",
		"/metrics/static/alpine.min.js",
	} {
		if !strings.Contains(body, asset) {
			t.Errorf("vendored asset %s not referenced in embed", asset)
		}
	}
	// ...and no external CDN or host-page dependency.
	for _, cdn := range []string{
		"cdn.tailwindcss.com", "unpkg.com", "fonts.googleapis.com", "cdnjs.cloudflare.com",
	} {
		if strings.Contains(body, cdn) {
			t.Errorf("embed still references external CDN %s", cdn)
		}
	}
}

func TestEmbedSuppressesChrome(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(DashboardSection{ID: "s", Items: []DashboardSectionItem{{ID: BlockInternals}}})
	rec := startAndServeEmbed(t, r, "section", "s")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed status = %d", rec.Code)
	}
	body := rec.Body.String()

	// The bare document carries the embed marker...
	if !strings.Contains(body, `data-embed="1"`) {
		t.Error("embed document missing data-embed marker")
	}
	// ...but no topbar chrome.
	if strings.Contains(body, `<header class="topbar"`) {
		t.Error("embed document still renders the topbar")
	}
	if strings.Contains(body, `id="tf-global"`) {
		t.Error("embed document still renders the global timeframe selector")
	}
	if strings.Contains(body, `id="edit-toggle"`) {
		t.Error("embed document still renders the edit toggle")
	}
	if strings.Contains(body, `class="sec-rename edit-only"`) {
		t.Error("embed document still renders section rename affordance")
	}
	if strings.Contains(body, `class="block-actions edit-only"`) {
		t.Error("embed document still renders block action affordances")
	}
	if strings.Contains(body, "resetLayout()") {
		t.Error("embed document still wires the reset layout action")
	}
	if strings.Contains(body, `onchange="setGlobalTimeframe"`) {
		t.Error("embed document still wires the global timeframe control")
	}
}

func TestDashboardUnaffectedByEmbed(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(DashboardSection{ID: "s", Items: []DashboardSectionItem{{ID: BlockInternals}}})
	ctx, cancel := context.WithCancel(context.Background())
	r.Start(ctx)
	defer func() { cancel(); r.Close() }()

	mux := http.NewServeMux()
	r.MountUI(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d", rec.Code)
	}
	body := rec.Body.String()

	// The normal dashboard keeps its chrome and carries no embed marker.
	if !strings.Contains(body, `<header class="topbar"`) {
		t.Error("dashboard missing its topbar")
	}
	if strings.Contains(body, `data-embed="1"`) {
		t.Error("dashboard incorrectly carries the embed marker")
	}
	if !strings.Contains(body, `id="tf-global"`) {
		t.Error("dashboard missing its global timeframe selector")
	}
}

func TestEmbedHTTPHandlerNilWhenDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.UI.Enabled = false
	r := newTestRegistry(t, cfg)
	if r.EmbedHTTPHandler() != nil {
		t.Error("EmbedHTTPHandler should return nil when the UI is disabled")
	}
}

func TestEmbedHTTPHandlerServesWhenMountedDirectly(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(DashboardSection{ID: "s", Items: []DashboardSectionItem{{ID: BlockInternals}}})
	rec := serveEmbedOnly(r, "section", "s")
	if rec.Code != http.StatusOK {
		t.Fatalf("directly mounted embed status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-section="s"`) {
		t.Error("directly mounted embed missing its section band")
	}
	if !strings.Contains(body, `data-embed="1"`) {
		t.Error("directly mounted embed missing data-embed marker")
	}
	if strings.Contains(body, `<header class="topbar"`) {
		t.Error("directly mounted embed still renders the topbar")
	}
}

func TestEmbedChartHonorsChartType(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.Register("latency", HistogramType, "request latency", nil, nil, 0, 0)
	r.Record("latency", 0.1)
	r.Record("latency", 0.5)
	r.Record("latency", 1.0)

	doc := `{"version":1,"panels":[{"id":"p1","metric":"latency","chart_type":"line"}],"order":{}}`
	if rec := configRequest(r.dashboardConfigHandler(), http.MethodPut, doc); rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body %s", rec.Code, rec.Body.String())
	}

	rec := startAndServeEmbed(t, r, "chart", "p1")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed chart status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	// The panel's saved chart_type override renders as a line canvas...
	if !strings.Contains(body, `<canvas class="chart-canvas"`) {
		t.Error("line chart type did not render a line canvas")
	}
	// ...not the default bars chart the histogram metric would otherwise draw.
	if strings.Contains(body, `<div class="bar-chart"`) {
		t.Error("bars chart rendered despite chart_type=line")
	}
}

func TestEmbedWrapsBasicAuth(t *testing.T) {
	cfg := DefaultConfig()
	cfg.UI.Auth.Username = "admin"
	cfg.UI.Auth.Password = "s3cret"
	r := newConfigRegistry(t, cfg)

	mux := http.NewServeMux()
	r.MountUI(mux)

	// No credentials → 401.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics/embed/block/internals", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("embed without auth status = %d, want 401", rec.Code)
	}

	// Valid credentials → 200 and the embed renders.
	req := httptest.NewRequest("GET", "/metrics/embed/block/internals", nil)
	req.SetBasicAuth("admin", "s3cret")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Errorf("embed with auth status = %d, want 200, body %s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `data-block="internals"`) {
		t.Error("authenticated embed missing its block band")
	}
}

func TestEmbedSectionHonorsBlockSize(t *testing.T) {
	r := newConfigRegistry(t, DefaultConfig())
	r.PresetDashboardSections(
		DashboardSection{ID: "main", Items: []DashboardSectionItem{{ID: BlockHistogram, Size: "12x8"}}},
	)
	rec := startAndServeEmbed(t, r, "section", "main")
	if rec.Code != http.StatusOK {
		t.Fatalf("embed section status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	if !strings.Contains(body, `data-block="histogram"`) {
		t.Error("embed section missing its block")
	}
	if !strings.Contains(body, `card-12x8`) {
		t.Error("per-item block size not applied to the embedded block")
	}
}
