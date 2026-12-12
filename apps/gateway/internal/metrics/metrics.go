package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	Registry        *prometheus.Registry
	RequestsTotal   *prometheus.CounterVec
	RequestDuration *prometheus.HistogramVec
	AuthFailures    prometheus.Counter
	PolicyDenials   prometheus.Counter
	JobsActive      prometheus.Gauge
	JobsQueued      prometheus.Gauge
	ReportsImported prometheus.Counter
	ReportFailures  prometheus.Counter
	RegisteredTools prometheus.Gauge
}

func New() *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		Registry: registry,
		RequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "monarch_http_requests_total",
			Help: "Total HTTP requests handled by the gateway.",
		}, []string{"method", "route", "status"}),
		RequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "monarch_http_request_duration_seconds",
			Help:    "HTTP request latency in seconds.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),
		AuthFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "monarch_auth_failures_total",
			Help: "Failed authentication attempts.",
		}),
		PolicyDenials: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "monarch_policy_denials_total",
			Help: "Authorization and policy denials.",
		}),
		JobsActive: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "monarch_jobs_active",
			Help: "Active internal jobs.",
		}),
		JobsQueued: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "monarch_jobs_queued",
			Help: "Queued internal jobs.",
		}),
		ReportsImported: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "monarch_reports_imported_total",
			Help: "Imported assessment reports.",
		}),
		ReportFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "monarch_report_validation_failures_total",
			Help: "Rejected report imports.",
		}),
		RegisteredTools: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "monarch_registered_tools",
			Help: "Registered tool integrations.",
		}),
	}
	registry.MustRegister(
		m.RequestsTotal, m.RequestDuration, m.AuthFailures, m.PolicyDenials,
		m.JobsActive, m.JobsQueued, m.ReportsImported, m.ReportFailures, m.RegisteredTools,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		route := "unmatched"
		if routeContext := chi.RouteContext(r.Context()); routeContext != nil {
			if pattern := routeContext.RoutePattern(); pattern != "" {
				route = pattern
			}
		}
		m.RequestsTotal.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
		m.RequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

func (w *statusRecorder) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
