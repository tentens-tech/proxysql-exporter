// Package config reads the exporter configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/tentens-tech/proxysql-exporter/pkg/collector"
)

// Environment variables.
const (
	EnvDebug           = "DEBUG"
	EnvDSN             = "MYSQL_DSN"
	EnvMetricsPort     = "METRICS_PORT"
	EnvListenAddress   = "LISTEN_ADDRESS"
	EnvCollectInterval = "COLLECT_INTERVAL"
	EnvDigestLimit     = "QUERY_DIGEST_LIMIT"
	EnvIncludePattern  = "INCLUDE_QUERY_PATTERN"
	EnvExcludePattern  = "EXCLUDE_QUERY_PATTERN"
)

// Defaults.
const (
	DefaultMetricsPort     = 9032
	DefaultCollectInterval = 9 * time.Second
	// DefaultConnectTimeout is used when the DSN doesn't set timeout.
	DefaultConnectTimeout = 5 * time.Second
)

// Config is the exporter configuration.
type Config struct {
	Debug bool
	// DSN of the ProxySQL admin interface, go-sql-driver/mysql syntax.
	DSN string
	// ListenAddress of the HTTP server, host:port.
	ListenAddress   string
	CollectInterval time.Duration
	DigestLimit     int
	IncludePatterns []string
	ExcludePatterns []string
}

// LookupFunc looks up an environment variable, like os.LookupEnv.
type LookupFunc func(string) (string, bool)

// Load reads the configuration. Errors never contain the DSN, it holds the
// password.
func Load(lookup LookupFunc) (Config, error) {
	get := func(k string) string {
		v, _ := lookup(k)
		return strings.TrimSpace(v)
	}
	c := Config{
		CollectInterval: DefaultCollectInterval,
		DigestLimit:     collector.DefaultDigestLimit,
	}

	switch strings.ToLower(get(EnvDebug)) {
	case "1", "true", "enabled", "yes", "on":
		c.Debug = true
	}

	dsn, err := normalizeDSN(get(EnvDSN))
	if err != nil {
		return c, err
	}
	c.DSN = dsn

	port := DefaultMetricsPort
	if v := get(EnvMetricsPort); v != "" {
		port, err = strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return c, fmt.Errorf("%s=%q: want a port number between 1 and 65535", EnvMetricsPort, v)
		}
	}
	c.ListenAddress = net.JoinHostPort(get(EnvListenAddress), strconv.Itoa(port))

	if v := get(EnvCollectInterval); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return c, fmt.Errorf("%s=%q: want a duration of at least 1s, e.g. 15s", EnvCollectInterval, v)
		}
		c.CollectInterval = d
	}

	if v := get(EnvDigestLimit); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return c, fmt.Errorf("%s=%q: want a positive number", EnvDigestLimit, v)
		}
		c.DigestLimit = n
	}

	c.IncludePatterns = collector.ParsePatterns(get(EnvIncludePattern))
	c.ExcludePatterns = collector.ParsePatterns(get(EnvExcludePattern))
	return c, nil
}

// normalizeDSN validates the DSN and sets a connect timeout if it has none, so
// an unreachable ProxySQL doesn't block a collection for minutes.
func normalizeDSN(dsn string) (string, error) {
	if dsn == "" {
		return "", fmt.Errorf("%s is not set", EnvDSN)
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		// The parser error may quote the DSN, don't pass it on.
		return "", errors.New(EnvDSN + " is not a valid DSN, want user:password@tcp(host:6032)/stats")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultConnectTimeout
	}
	return cfg.FormatDSN(), nil
}
