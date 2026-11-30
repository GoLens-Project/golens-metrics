// Package golens is a lightweight, declarative observability middleware for Go
// applications. It provides a "Swagger-like" developer experience by enabling
// automatic metric collection through HTTP middleware, while decoupling the
// Collection (Middleware), Registry (Source of Truth), and Exposition
// (UI/OTLP) layers.
//
// Quick start:
//
//	cfg := golens.DefaultConfig()
//	cfg.OTLP.Enabled = true
//	r, _ := golens.New(cfg)
//	r.Start(context.Background())
//	defer r.Close()
//
//	mux := http.NewServeMux()
//	r.MountUI(mux)
//	mux.HandleFunc("/", handler)
//	http.ListenAndServe(":8080", r.Middleware(mux))
//
// GoLens is zero-config for small services (an in-memory-only registry works
// out of the box) and production-ready via standard OpenTelemetry (OTLP/HTTP)
// integration.
package golens

import (
	"context"
	"log"
	"net/http"

	ig "github.com/GoLens-Project/golens-metrics/internal/golens"
)

// Version is the library semantic version.
const Version = "0.1.0"

// Configuration types.
type (
	Config                = ig.Config
	StorageConfig         = ig.StorageConfig
	OTLPConfig            = ig.OTLPConfig
	UIConfig              = ig.UIConfig
	LabelsConfig          = ig.LabelsConfig
	RuntimeMetricsConfig  = ig.RuntimeMetricsConfig
	AlertsConfig          = ig.AlertsConfig
	AuthConfig            = ig.AuthConfig
)

// Alerting types.
type (
	AlertTemplate   = ig.AlertTemplate
	AlertCondition  = ig.AlertCondition
	AlertRule       = ig.AlertRule
	AlertData       = ig.AlertData
	AlertLogEntry   = ig.AlertLogEntry
	EmailMessage    = ig.EmailMessage
	EmailNotifier   = ig.EmailNotifier
	LogNotifier     = ig.LogNotifier
	AlertStore      = ig.AlertStore
)

// Dashboard types.
type (
	DashboardConfig      = ig.DashboardConfig
	DashboardSection     = ig.DashboardSection
	DashboardSectionItem = ig.DashboardSectionItem
	DashboardPanel       = ig.DashboardPanel
	DashboardOrder       = ig.DashboardOrder
)

// Metric types.
type (
	MetricType   = ig.MetricType
	Label        = ig.Label
	Metric       = ig.Metric
	MetricSnapshot = ig.MetricSnapshot
	BucketSnapshot = ig.BucketSnapshot
)

// Metric type values.
const (
	CounterType   = ig.CounterType
	GaugeType     = ig.GaugeType
	HistogramType = ig.HistogramType
)

// Endpoint latency types.
type (
	EndpointLatencySnapshot = ig.EndpointLatencySnapshot
)

// Cardinality types.
type (
	CardinalitySnapshot = ig.CardinalitySnapshot
)

// History types.
type (
	HistorySeries = ig.HistorySeries
)

// Storage types.
type (
	HistogramBucket = ig.HistogramBucket
	AggregatedMetric = ig.AggregatedMetric
	Query           = ig.Query
	Storage         = ig.Storage
	HistoryPoint    = ig.HistoryPoint
)

// Hooking types.
type (
	HookBuilder   = ig.HookBuilder
	ExtractFunc   = ig.ExtractFunc
)

// Core type.
type Registry = ig.Registry

// Constants.
const (
	MetricGoAllocBytes     = ig.MetricGoAllocBytes
	MetricGoSysBytes       = ig.MetricGoSysBytes
	MetricGoHeapInuse      = ig.MetricGoHeapInuse
	MetricGoHeapObjects    = ig.MetricGoHeapObjects
	MetricGoGoroutines     = ig.MetricGoGoroutines
	MetricCPUUsagePercent  = ig.MetricCPUUsagePercent
)
const (
	ConditionGT  = ig.ConditionGT
	ConditionGTE = ig.ConditionGTE
	ConditionLT  = ig.ConditionLT
	ConditionLTE = ig.ConditionLTE
	ConditionEQ  = ig.ConditionEQ
)

// Block id constants.
const (
	BlockRuntimeHealth = ig.BlockRuntimeHealth
	BlockHistogram     = ig.BlockHistogram
	BlockHooks         = ig.BlockHooks
	BlockAllMetrics    = ig.BlockAllMetrics
	BlockEndpoints     = ig.BlockEndpoints
	BlockInternals     = ig.BlockInternals
)

// Variables.
var (
	DefaultAlertTemplates   = ig.DefaultAlertTemplates
	DefaultHistogramBounds  = ig.DefaultHistogramBounds
)

// Package-level functions.
func DefaultConfig() ig.Config { return ig.DefaultConfig() }
func LoadConfig(path string) (ig.Config, error) { return ig.LoadConfig(path) }
func NewLogNotifier() *ig.LogNotifier { return ig.NewLogNotifier() }
func New(cfg ig.Config) (*ig.Registry, error) { return ig.New(cfg) }

// SanitizeLabelValue applies configured label sanitization rules to a value
// (paths, max length, fingerprinting) and returns the sanitized value.
func SanitizeLabelValue(name, value string, cfg ig.LabelsConfig) string {
	return ig.SanitizeLabelValue(name, value, cfg)
}

// SanitizeLabels applies sanitization to all labels in a slice.
func SanitizeLabels(labels []ig.Label, cfg ig.LabelsConfig) []ig.Label {
	return ig.SanitizeLabels(labels, cfg)
}

// Handler is a convenience that wraps an http.Handler with the GoLens
// middleware, mounts the UI, and starts the background loop. The caller must
// Close the returned Registry on shutdown. Useful for the simplest "mount and
// go" workflow.
func Handler(cfg ig.Config, next http.Handler) (*ig.Registry, http.Handler) {
	r, err := ig.New(cfg)
	if err != nil {
		// Fall back to defaults on misconfiguration so the app still runs —
		// but never silently: the fallback can drop configured auth.
		log.Printf("[golens] config rejected, falling back to defaults: %v", err)
		r, _ = ig.New(ig.DefaultConfig())
	}
	_ = r.Start(context.Background())
	mux := http.NewServeMux()
	r.MountUI(mux)
	mux.Handle("/", next)
	return r, r.Middleware(mux)
}
