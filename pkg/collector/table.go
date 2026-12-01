// Package collector reads the ProxySQL statistics tables and exposes them as
// Prometheus metrics.
//
// Every collector runs one query against the ProxySQL admin interface and keeps
// the rows of the last successful run as a snapshot. A scrape exposes the
// snapshot, so it never queries ProxySQL itself, and series that disappear from
// a table (a removed backend, a digest that left the top list) disappear from
// /metrics with the next collection.
package collector

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

// Querier is the part of *sql.DB the collectors use.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Collector is a Prometheus collector for one ProxySQL statistics table.
type Collector interface {
	prometheus.Collector
	// Name identifies the collector in logs and self metrics.
	Name() string
	// Update queries ProxySQL and replaces the snapshot.
	Update(ctx context.Context, db Querier) error
	// Clear drops the snapshot, so stale values aren't exposed.
	Clear()
}

// metricSpec describes one gauge built from one value column.
type metricSpec struct {
	name string
	help string
}

// row is one result row: label values followed by metric values.
type row struct {
	labels []string
	values []float64
}

// table is a snapshot of a query result: the first len(labels) columns are the
// labels, the next len(metrics) columns are the values, in this order.
type table struct {
	name   string
	labels []string
	descs  []*prometheus.Desc

	mu   sync.RWMutex
	rows []row
}

func newTable(name string, labels []string, specs []metricSpec) *table {
	t := &table{name: name, labels: labels}
	for _, s := range specs {
		t.descs = append(t.descs, prometheus.NewDesc(s.name, s.help, labels, nil))
	}
	return t
}

func (t *table) Name() string { return t.name }

// Describe implements prometheus.Collector.
func (t *table) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range t.descs {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (t *table) Collect(ch chan<- prometheus.Metric) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, r := range t.rows {
		for i, d := range t.descs {
			m, err := prometheus.NewConstMetric(d, prometheus.GaugeValue, r.values[i], r.labels...)
			if err != nil {
				m = prometheus.NewInvalidMetric(d, err)
			}
			ch <- m
		}
	}
}

// Clear drops the snapshot.
func (t *table) Clear() {
	t.mu.Lock()
	t.rows = nil
	t.mu.Unlock()
}

// load runs the query and replaces the snapshot with its rows. Rows with the
// same label values are merged, the last one wins, so a scrape never exposes
// the same series twice.
func (t *table) load(ctx context.Context, db Querier, query string) error {
	rs, err := db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("%s: query: %w", t.name, err)
	}
	defer func() { _ = rs.Close() }()

	nl, nv := len(t.labels), len(t.descs)
	labels := make([]sql.NullString, nl)
	values := make([]sql.NullFloat64, nv)
	dest := make([]any, 0, nl+nv)
	for i := range labels {
		dest = append(dest, &labels[i])
	}
	for i := range values {
		dest = append(dest, &values[i])
	}

	index := map[string]int{}
	var rows []row
	for rs.Next() {
		if err := rs.Scan(dest...); err != nil {
			return fmt.Errorf("%s: scan: %w", t.name, err)
		}
		r := row{labels: make([]string, nl), values: make([]float64, nv)}
		for i, l := range labels {
			// Label values must be valid UTF-8, digest texts may be cut in the
			// middle of a character.
			r.labels[i] = strings.ToValidUTF8(l.String, "�")
		}
		for i, v := range values {
			r.values[i] = v.Float64
		}
		key := strings.Join(r.labels, "\xff")
		if i, ok := index[key]; ok {
			rows[i] = r
			continue
		}
		index[key] = len(rows)
		rows = append(rows, r)
	}
	if err := rs.Err(); err != nil {
		return fmt.Errorf("%s: rows: %w", t.name, err)
	}

	t.mu.Lock()
	t.rows = rows
	t.mu.Unlock()
	return nil
}
