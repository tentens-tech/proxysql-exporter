package config

import (
	"strings"
	"testing"
	"time"
)

const dsn = "radmin:secret@tcp(proxysql:6032)/stats"

func env(kv map[string]string) LookupFunc {
	return func(k string) (string, bool) {
		v, ok := kv[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{EnvDSN: dsn}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Debug {
		t.Error("debug is on by default")
	}
	if c.ListenAddress != ":9032" {
		t.Errorf("listen address %q, want :9032", c.ListenAddress)
	}
	if c.CollectInterval != 9*time.Second {
		t.Errorf("interval %s, want 9s", c.CollectInterval)
	}
	if c.DigestLimit != 10 {
		t.Errorf("digest limit %d, want 10", c.DigestLimit)
	}
	if c.IncludePatterns != nil || c.ExcludePatterns != nil {
		t.Errorf("patterns %q %q, want none", c.IncludePatterns, c.ExcludePatterns)
	}
	if !strings.Contains(c.DSN, "timeout=5s") {
		t.Errorf("DSN %q has no connect timeout", c.DSN)
	}
}

func TestAll(t *testing.T) {
	c, err := Load(env(map[string]string{
		EnvDebug:           "true",
		EnvDSN:             dsn + "?timeout=1s",
		EnvMetricsPort:     " 9100 ",
		EnvListenAddress:   "127.0.0.1",
		EnvCollectInterval: "30s",
		EnvDigestLimit:     "50",
		EnvIncludePattern:  "'select%', 'insert%'",
		EnvExcludePattern:  "'commit%'",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Debug || c.ListenAddress != "127.0.0.1:9100" || c.CollectInterval != 30*time.Second || c.DigestLimit != 50 {
		t.Errorf("got %+v", c)
	}
	if strings.Join(c.IncludePatterns, "|") != "select%|insert%" || strings.Join(c.ExcludePatterns, "|") != "commit%" {
		t.Errorf("patterns %q %q", c.IncludePatterns, c.ExcludePatterns)
	}
	if !strings.Contains(c.DSN, "timeout=1s") {
		t.Errorf("DSN %q lost its timeout", c.DSN)
	}
}

func TestDebugValues(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "true": true, "enabled": true, "TRUE": true, "0": false, "false": false, "": false} {
		c, err := Load(env(map[string]string{EnvDSN: dsn, EnvDebug: v}))
		if err != nil {
			t.Fatal(err)
		}
		if c.Debug != want {
			t.Errorf("DEBUG=%q: got %v", v, c.Debug)
		}
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"no DSN", map[string]string{}, "MYSQL_DSN is not set"},
		{"bad DSN", map[string]string{EnvDSN: "radmin:topsecret@proxysql:6032"}, "MYSQL_DSN is not a valid DSN"},
		{"bad port", map[string]string{EnvDSN: dsn, EnvMetricsPort: "http"}, "METRICS_PORT"},
		{"port out of range", map[string]string{EnvDSN: dsn, EnvMetricsPort: "70000"}, "METRICS_PORT"},
		{"bad interval", map[string]string{EnvDSN: dsn, EnvCollectInterval: "9"}, "COLLECT_INTERVAL"},
		{"short interval", map[string]string{EnvDSN: dsn, EnvCollectInterval: "100ms"}, "COLLECT_INTERVAL"},
		{"bad limit", map[string]string{EnvDSN: dsn, EnvDigestLimit: "0"}, "QUERY_DIGEST_LIMIT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error with %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "topsecret") {
				t.Errorf("the error leaks the password: %v", err)
			}
		})
	}
}
