package main

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestRunConfigError(t *testing.T) {
	t.Setenv("MYSQL_DSN", "")
	if err := run(); err == nil || !strings.Contains(err.Error(), "MYSQL_DSN") {
		t.Errorf("got %v", err)
	}
}

func TestRunListenError(t *testing.T) {
	t.Setenv("MYSQL_DSN", "radmin:radmin@tcp(127.0.0.1:1)/stats")
	t.Setenv("LISTEN_ADDRESS", "256.0.0.1")
	t.Setenv("COLLECT_INTERVAL", "1s")
	if err := run(); err == nil || !strings.Contains(err.Error(), "http server") {
		t.Errorf("got %v", err)
	}
}

func TestBuildInfo(t *testing.T) {
	if n := testutil.CollectAndCount(buildInfo(), "proxysql_exporter_build_info"); n != 1 {
		t.Errorf("got %d series, want 1", n)
	}
}

func TestQuoteAll(t *testing.T) {
	if got := quoteAll([]string{"select %", "insert%"}); got != "'select %', 'insert%'" {
		t.Errorf("got %s", got)
	}
}
