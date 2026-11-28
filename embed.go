package golens

import (
	"bytes"
	"net/http"
	"strings"
)

// embedHandler serves a minimal, self-bootstrapping embed document for a
// single dashboard unit: a section, a pinned panel (chart), or a well-known
// block. It reuses the exact page-data build and templates of the dashboard
// page (metricsPageData), differing only in the filtered section tree and the
// Embed template flag. One rendering path, no second stack.
func (r *Registry) embedHandler() http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		kind := req.PathValue("kind")
		id := req.PathValue("id")

		// MountUI registers with placeholders ({kind}/{id}), but a direct
		// mount of EmbedHTTPHandler() on a literal path has no path values;
		// fall back to extracting kind/id from the URL path so both work.
		if kind == "" || id == "" {
			kind, id = embedKindIDFromPath(req.URL.Path)
		}

		var secs []DashboardSection
		var snaps []MetricSnapshot
		var opts cardOptions

		switch kind {
		case "section":
			secs = r.filterSectionSubtree(id)
			if len(secs) == 0 {
				http.NotFound(w, req)
				return
			}
			opts = r.cardOptions()
			snaps = r.Snapshots()

		case "chart":
			r.dashMu.Lock()
			d := r.dash
			p := r.findPanelByID(d, id)
			r.dashMu.Unlock()
			if p == nil {
				http.NotFound(w, req)
				return
			}
			opts = r.cardOptions()
			// Render the panel's metric as the all-metrics card so its saved
			// chart type / size overrides apply. The all-metrics block renders
			// exactly this card because snaps is narrowed to this metric.
			secs = []DashboardSection{
				{ID: "embed-chart", Name: "Chart", Items: []DashboardSectionItem{{ID: BlockAllMetrics}}},
			}
			if s, ok := r.Snapshot(p.Metric); ok {
				snaps = []MetricSnapshot{s}
			}
			if opts.panels != nil {
				opts.panels = map[string]DashboardPanel{p.Metric: *p}
			}

		case "block":
			if !wellKnownBlocks[id] {
				http.NotFound(w, req)
				return
			}
			secs = []DashboardSection{
				{ID: "embed-block", Name: blockDisplayName(id), Items: []DashboardSectionItem{{ID: id}}},
			}
			opts = r.cardOptions()
			snaps = r.Snapshots()

		default:
			http.NotFound(w, req)
			return
		}

		data := r.metricsPageData(snaps, secs, opts, true)

		var buf bytes.Buffer
		if err := dashboardTpl.Execute(&buf, data); err != nil {
			http.Error(w, "embed render error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(buf.Bytes())
	})
}

// embedKindIDFromPath extracts kind and id from a literal-path embed URL
// such as /metrics/embed/section/s, where no route placeholders exist.
func embedKindIDFromPath(p string) (string, string) {
	p = strings.TrimPrefix(p, "/metrics/embed/")
	parts := strings.SplitN(p, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", ""
	}
	return parts[0], parts[1]
}

// filterSectionSubtree returns the section with the given id and all of its
// descendants, in tree order. Returns nil when no such section exists.
func (r *Registry) filterSectionSubtree(id string) []DashboardSection {
	r.dashMu.Lock()
	defer r.dashMu.Unlock()
	secs := r.effectiveSections(r.dash)
	byID := make(map[string]*DashboardSection, len(secs))
	for i := range secs {
		byID[secs[i].ID] = &secs[i]
	}
	root, ok := byID[id]
	if !ok {
		return nil
	}
	var out []DashboardSection
	var collect func(s *DashboardSection)
	collect = func(s *DashboardSection) {
		out = append(out, *s)
		for i := range secs {
			if secs[i].Parent == s.ID {
				collect(&secs[i])
			}
		}
	}
	collect(root)
	return out
}

// findPanelByID returns the panel with the given id, or nil.
func (r *Registry) findPanelByID(d *DashboardConfig, id string) *DashboardPanel {
	for i := range d.Panels {
		if d.Panels[i].ID == id {
			return &d.Panels[i]
		}
	}
	return nil
}

// blockDisplayName returns the human-readable name for a well-known block id.
func blockDisplayName(id string) string {
	switch id {
	case BlockRuntimeHealth:
		return "Runtime Health"
	case BlockHistogram:
		return "Histogram Time-Series"
	case BlockHooks:
		return "Hooks"
	case BlockAllMetrics:
		return "All Metrics"
	case BlockEndpoints:
		return "Endpoint Latency"
	case BlockInternals:
		return "Internals"
	}
	return id
}
