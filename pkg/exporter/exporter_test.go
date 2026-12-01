package exporter

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/tentens-tech/proxysql-exporter/pkg/collector"
)

// fake is a collector with one gauge that fails on demand.
type fake struct {
	name    string
	fail    atomic.Bool
	updates atomic.Int32
	desc    *prometheus.Desc
	has     atomic.Bool
}

func newFake(name string) *fake {
	return &fake{name: name, desc: prometheus.NewDesc("fake_"+name, "Fake.", nil, nil)}
}

func (f *fake) Name() string                        { return f.name }
func (f *fake) Describe(ch chan<- *prometheus.Desc) { ch <- f.desc }
func (f *fake) Collect(ch chan<- prometheus.Metric) {
	if f.has.Load() {
		ch <- prometheus.MustNewConstMetric(f.desc, prometheus.GaugeValue, 1)
	}
}
func (f *fake) Clear() { f.has.Store(false) }
func (f *fake) Update(context.Context, collector.Querier) error {
	f.updates.Add(1)
	if f.fail.Load() {
		return errors.New("boom")
	}
	f.has.Store(true)
	return nil
}

func TestCollect(t *testing.T) {
	a, b := newFake("a"), newFake("b")
	reg := prometheus.NewRegistry()
	e := New(nil, time.Second, reg, a, b)

	if got := testutil.ToFloat64(e.up); got != 0 {
		t.Errorf("proxysql_up before the first collection: %v, want 0", got)
	}
	if !e.Collect(context.Background()) {
		t.Fatal("collection failed")
	}
	if got := testutil.ToFloat64(e.up); got != 1 {
		t.Errorf("proxysql_up: %v, want 1", got)
	}

	b.fail.Store(true)
	if e.Collect(context.Background()) {
		t.Fatal("collection succeeded with a failing collector")
	}
	if got := testutil.ToFloat64(e.up); got != 0 {
		t.Errorf("proxysql_up: %v, want 0", got)
	}
	if got := testutil.ToFloat64(e.errors.WithLabelValues("b")); got != 1 {
		t.Errorf("errors of b: %v, want 1", got)
	}
	if got := testutil.ToFloat64(e.errors.WithLabelValues("a")); got != 0 {
		t.Errorf("errors of a: %v, want 0", got)
	}
	// the failing collector is cleared, the other one keeps its series
	if n := testutil.CollectAndCount(a); n != 1 {
		t.Errorf("a: %d series, want 1", n)
	}
	if n := testutil.CollectAndCount(b); n != 0 {
		t.Errorf("b: %d series, want 0", n)
	}

	b.fail.Store(false)
	if !e.Collect(context.Background()) || testutil.ToFloat64(e.up) != 1 {
		t.Error("no recovery after the error")
	}
}

func TestCollectCanceled(t *testing.T) {
	a := newFake("a")
	a.fail.Store(true)
	e := New(nil, time.Second, prometheus.NewRegistry(), a)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.Collect(ctx)
	if got := testutil.ToFloat64(e.errors.WithLabelValues("a")); got != 0 {
		t.Errorf("a canceled collection counts as an error: %v", got)
	}
}

func TestRun(t *testing.T) {
	a := newFake("a")
	e := New(nil, 20*time.Millisecond, prometheus.NewRegistry(), a)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()

	deadline := time.Now().Add(5 * time.Second)
	for a.updates.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("only %d collections", a.updates.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run doesn't stop")
	}
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestHandler(t *testing.T) {
	a := newFake("a")
	e := New(nil, time.Second, prometheus.NewRegistry(), a)
	e.Collect(context.Background())
	h := e.Handler()

	code, body := get(t, h, "/metrics")
	if code != http.StatusOK {
		t.Fatalf("/metrics: %d", code)
	}
	for _, want := range []string{
		"proxysql_up 1",
		"fake_a 1",
		`proxysql_exporter_collect_errors_total{collector="a"} 0`,
		"proxysql_exporter_last_collect_duration_seconds ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %q:\n%s", want, body)
		}
	}

	if code, body := get(t, h, "/health"); code != http.StatusOK || body != "ok\n" {
		t.Errorf("/health: %d %q", code, body)
	}
	if code, body := get(t, h, "/"); code != http.StatusOK || !strings.Contains(body, `href="/metrics"`) {
		t.Errorf("/: %d %q", code, body)
	}
	if code, _ := get(t, h, "/nope"); code != http.StatusNotFound {
		t.Errorf("/nope: %d, want 404", code)
	}
}
