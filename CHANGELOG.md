# Changelog

All notable changes to this project are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.3.0] - 2026-12-01

First release on GitHub. The metric names and labels are unchanged.

### Added

- `COLLECT_INTERVAL` (default `9s`, the previous fixed interval), `QUERY_DIGEST_LIMIT` (default `10`, the previous
  fixed limit) and `LISTEN_ADDRESS` environment variables.
- `METRICS_PORT` defaults to `9032`.
- `/health` endpoint and a landing page on `/`.
- `-version` flag.
- `proxysql_exporter_build_info`, `proxysql_exporter_collect_errors_total{collector}` and
  `proxysql_exporter_last_collect_duration_seconds` self-metrics; help text for `proxysql_up`.
- A connect timeout of 5s when `MYSQL_DSN` doesn't set `timeout`.
- Multi-arch container image on `ghcr.io/tentens-tech/proxysql-exporter`, signed with cosign, with SBOM and
  provenance, and release binaries for linux/amd64 and linux/arm64.
- Unit, fuzz and Docker-based end-to-end tests against a real ProxySQL, CI and security scanning.

### Changed

- Go 1.26 and up-to-date dependencies. GORM is replaced with `database/sql` and go-sql-driver/mysql.
- Module path is `github.com/tentens-tech/proxysql-exporter`.
- The image is based on `distroless/static` instead of Alpine, runs as UID:GID `1010:1010` instead of root, and
  the binary is `/usr/local/bin/proxysql-exporter` instead of `/app/app`. The binary is no longer packed with UPX.
- The exporter starts when ProxySQL is not reachable yet and exports `proxysql_up 0` until it is; previously it
  exited with status 1.
- Scrapes return the result of the last collection. Series that disappear from a ProxySQL table (a removed server, a
  digest that left the top list) disappear from `/metrics`; previously they were exported with their last value
  forever. When a collection of a table fails, its series are dropped until it succeeds again.
- `INCLUDE_QUERY_PATTERN` and `EXCLUDE_QUERY_PATTERN` patterns no longer need single quotes, empty items are
  ignored, and quotes inside a pattern are escaped: a pattern is always matched as text and can't change the query.
- Help texts of `proxysql_query_min_time` and `proxysql_query_max_time` describe the shortest and the longest
  execution time.
- The HTTP server has read, write and idle timeouts, and shuts down gracefully on `SIGTERM` and `SIGINT`.
- An invalid `MYSQL_DSN` is reported without its content, so the password doesn't end up in the logs.

### Fixed

- `proxysql_up` went back to `1` after a failed collection; it is now `0` until all tables are read successfully.
- The connection pool metrics of a server in the writer and the reader hostgroup of a replication hostgroup were
  overwritten by one of the two rows, usually with the values of the idle reader hostgroup. The rows are now summed,
  `proxysql_latency_us` is the highest of them.
- A digest text that ProxySQL cut in the middle of a UTF-8 character crashed the exporter; invalid bytes are now
  replaced with U+FFFD.
- The README listed `proxysql_latency_ns`, the exported metric is `proxysql_latency_us`; `proxysql_command_cnt_100ms`
  was missing from the list.

[Unreleased]: https://github.com/tentens-tech/proxysql-exporter/compare/v1.3.0...HEAD
[1.3.0]: https://github.com/tentens-tech/proxysql-exporter/releases/tag/v1.3.0
