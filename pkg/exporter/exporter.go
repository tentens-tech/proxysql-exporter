// Package exporter collects the ProxySQL statistics on a fixed interval and
// serves them over HTTP.
package exporter

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"

	"github.com/tentens-tech/proxysql-exporter/pkg/collector"
)

// Exporter runs the collectors against ProxySQL and keeps their results in a
// registry.
type Exporter struct {
	db         collector.Querier
	interval   time.Duration
	collectors []collector.Collector
	registry   *prometheus.Registry

	up       prometheus.Gauge
	errors   *prometheus.CounterVec
	duration prometheus.Gauge
}

// New returns an exporter that registers the collectors in registry.
func New(db collector.Querier, interval time.Duration, registry *prometheus.Registry, collectors ...collector.Collector) *Exporter {
	e := &Exporter{
		db:         db,
		interval:   interval,
		collectors: collectors,
		registry:   registry,
		up: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "proxysql_up",
			Help: "Whether the last collection from ProxySQL succeeded (1) or not (0)",
		}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proxysql_exporter_collect_errors_total",
			Help: "Failed collections, by collector",
		}, []string{"collector"}),
		duration: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "proxysql_exporter_last_collect_duration_seconds",
			Help: "Duration of the last collection from ProxySQL",
		}),
	}
	registry.MustRegister(e.up, e.errors, e.duration)
	for _, c := range collectors {
		registry.MustRegister(c)
		// Expose the counter as 0 before the first error
		e.errors.WithLabelValues(c.Name())
	}
	return e
}

// Run collects once at once and then every interval until ctx is done.
func (e *Exporter) Run(ctx context.Context) {
	t := time.NewTicker(e.interval)
	defer t.Stop()
	for {
		e.Collect(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Collect runs every collector once and sets proxysql_up. A collector that
// fails exposes no series until it succeeds again. It returns whether all
// collectors succeeded.
func (e *Exporter) Collect(ctx context.Context) bool {
	start := time.Now()
	// A collection may not overlap with the next one
	ctx, cancel := context.WithTimeout(ctx, e.interval)
	defer cancel()

	ok := true
	for _, c := range e.collectors {
		if err := c.Update(ctx, e.db); err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return false
			}
			ok = false
			c.Clear()
			e.errors.WithLabelValues(c.Name()).Inc()
			log.Errorf("Collect %s: %v", c.Name(), err)
			continue
		}
		log.Debugf("Collected %s", c.Name())
	}

	if ok {
		e.up.Set(1)
	} else {
		e.up.Set(0)
	}
	e.duration.Set(time.Since(start).Seconds())
	return ok
}

// Handler returns the HTTP handler: /metrics and /health.
func (e *Exporter) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(e.registry, promhttp.HandlerOpts{
		ErrorLog:      log.StandardLogger(),
		ErrorHandling: promhttp.ContinueOnError,
	}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>ProxySQL exporter</title></head><body><h1>ProxySQL exporter</h1><p><a href="/metrics">Metrics</a></p></body></html>` + "\n"))
	})
	return mux
}
