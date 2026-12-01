// Command proxysql-exporter exports the statistics of the ProxySQL admin
// interface as Prometheus metrics.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	log "github.com/sirupsen/logrus"

	"github.com/tentens-tech/proxysql-exporter/pkg/collector"
	"github.com/tentens-tech/proxysql-exporter/pkg/config"
	"github.com/tentens-tech/proxysql-exporter/pkg/exporter"
)

// version is set at build time with -ldflags "-X main.version=..."
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	if err := run(); err != nil {
		log.Error(err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	if cfg.Debug {
		log.SetLevel(log.DebugLevel)
	}
	log.Infof("proxysql-exporter %s, collect interval %s", version, cfg.CollectInterval)
	if len(cfg.IncludePatterns) > 0 {
		log.Infof("Query digest include patterns: %s", quoteAll(cfg.IncludePatterns))
	}
	if len(cfg.ExcludePatterns) > 0 {
		log.Infof("Query digest exclude patterns: %s", quoteAll(cfg.ExcludePatterns))
	}

	// sql.Open doesn't connect: ProxySQL may start after the exporter,
	// proxysql_up is 0 until it is reachable.
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return fmt.Errorf("open %s: %w", config.EnvDSN, err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(5 * cfg.CollectInterval)

	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		buildInfo(),
	)
	exp := exporter.New(db, cfg.CollectInterval, registry,
		collector.NewConnectionPool(),
		collector.NewQueryDigest(cfg.IncludePatterns, cfg.ExcludePatterns, cfg.DigestLimit),
		collector.NewCommandCounters(),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           exp.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Infof("Listen on %s", cfg.ListenAddress)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
		close(errc)
	}()

	done := make(chan struct{})
	go func() {
		exp.Run(ctx)
		close(done)
	}()

	select {
	case err := <-errc:
		stop()
		<-done
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	log.Info("Shutting down")
	<-done
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// quoteAll formats patterns like INCLUDE_QUERY_PATTERN: 'a', 'b'
func quoteAll(patterns []string) string {
	q := make([]string, len(patterns))
	for i, p := range patterns {
		q[i] = "'" + p + "'"
	}
	return strings.Join(q, ", ")
}

func buildInfo() prometheus.Collector {
	g := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "proxysql_exporter_build_info",
		Help: "Version of the exporter and of Go it was built with, the value is always 1",
	}, []string{"version", "goversion"})
	g.WithLabelValues(version, runtime.Version()).Set(1)
	return g
}
