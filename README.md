# proxysql-exporter

[![CI](https://github.com/tentens-tech/proxysql-exporter/actions/workflows/ci.yml/badge.svg)](https://github.com/tentens-tech/proxysql-exporter/actions/workflows/ci.yml)
[![CodeQL](https://github.com/tentens-tech/proxysql-exporter/actions/workflows/codeql.yml/badge.svg)](https://github.com/tentens-tech/proxysql-exporter/actions/workflows/codeql.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/tentens-tech/proxysql-exporter/badge)](https://scorecard.dev/viewer/?uri=github.com/tentens-tech/proxysql-exporter)
[![codecov](https://codecov.io/gh/tentens-tech/proxysql-exporter/branch/main/graph/badge.svg)](https://codecov.io/gh/tentens-tech/proxysql-exporter)
[![Go Report Card](https://goreportcard.com/badge/github.com/tentens-tech/proxysql-exporter)](https://goreportcard.com/report/github.com/tentens-tech/proxysql-exporter)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/tentens-tech/proxysql-exporter)](https://github.com/tentens-tech/proxysql-exporter/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/tentens-tech/proxysql-exporter)](https://go.dev/)

Prometheus exporter for [ProxySQL](https://proxysql.com/). It reads the statistics tables of the ProxySQL admin
interface on a fixed interval and serves them on `:9032/metrics`:

- **Connection pool** - connections, queries, traffic and latency per backend server
  (`stats_mysql_connection_pool`).
- **Query digest** - the most executed queries, with include and exclude filters (`stats_mysql_query_digest`).
- **Command counters** - the number of commands of every type, grouped into execution time buckets
  (`stats_mysql_commands_counters`).

Hostgroups that belong to a replication hostgroup are labelled with its `comment`, so a writer and a reader
hostgroup show up as one cluster name instead of two numbers.

A scrape never queries ProxySQL: it returns the result of the last collection, so scrapes are cheap and a slow
admin interface can't make them time out.

## Contents

- [Quick start](#quick-start)
- [Installation](#installation)
- [Configuration](#configuration)
  - [Query digest filters](#query-digest-filters)
  - [ProxySQL admin user](#proxysql-admin-user)
- [Endpoints](#endpoints)
- [Metrics](#metrics)
- [Security](#security)
- [Development](#development)
- [Contributing](#contributing)
- [Maintainers](#maintainers)
- [License](#license)

## Quick start

### Docker

The exporter has to reach the ProxySQL admin interface. With ProxySQL in a container, run the exporter in the same
Docker network (`proxysql-net` here) and use the container name of ProxySQL in the DSN:

```sh
docker run -d --network proxysql-net -p 9032:9032 \
  -e MYSQL_DSN='radmin:radmin@tcp(proxysql:6032)/stats' \
  ghcr.io/tentens-tech/proxysql-exporter:latest

curl -s localhost:9032/metrics | grep ^proxysql_
```

[examples/docker-compose.yaml](examples/docker-compose.yaml) starts a complete playground: MariaDB behind ProxySQL,
the exporter and a client that sends queries.

```sh
docker compose -f examples/docker-compose.yaml up
```

### Kubernetes sidecar

Run the exporter next to ProxySQL in the same pod and point it to the admin interface on localhost. The full example
is [examples/kubernetes/sidecar.yaml](examples/kubernetes/sidecar.yaml):

```yaml
- name: proxysql-exporter
  image: ghcr.io/tentens-tech/proxysql-exporter:v1.3.0
  env:
    - name: MYSQL_DSN
      valueFrom:
        secretKeyRef:
          name: proxysql-exporter
          key: MYSQL_DSN
  ports:
    - name: metrics
      containerPort: 9032
  livenessProbe:
    httpGet:
      path: /health
      port: metrics
  securityContext:
    runAsNonRoot: true
    readOnlyRootFilesystem: true
    allowPrivilegeEscalation: false
    capabilities:
      drop: [ALL]
```

### From source

```sh
MYSQL_DSN='radmin:radmin@tcp(127.0.0.1:6032)/stats' DEBUG=1 go run .
```

## Installation

### Docker image

Multi-arch images (linux/amd64, linux/arm64) are published to the GitHub Container Registry:

```sh
docker pull ghcr.io/tentens-tech/proxysql-exporter:latest   # latest release
docker pull ghcr.io/tentens-tech/proxysql-exporter:v1.3.0   # a specific release
```

The image is based on `distroless/static`, runs as UID:GID `1010:1010` and works with a read-only root filesystem.
Images are signed with cosign and carry an SBOM and a provenance attestation,
see [Verifying releases](SECURITY.md#verifying-releases).

### Binary

Binaries for linux/amd64 and linux/arm64 and their `checksums.txt` are attached to every
[GitHub release](https://github.com/tentens-tech/proxysql-exporter/releases):

```sh
VERSION=v1.3.0
curl -fsSLO "https://github.com/tentens-tech/proxysql-exporter/releases/download/${VERSION}/proxysql-exporter_${VERSION}_linux_amd64.tar.gz"
tar xzf "proxysql-exporter_${VERSION}_linux_amd64.tar.gz" proxysql-exporter
```

### Go

```sh
go install github.com/tentens-tech/proxysql-exporter@latest
```

## Configuration

The exporter is configured with environment variables. `-version` prints the version and exits.

| Variable | Default | Description |
| --- | --- | --- |
| `MYSQL_DSN` | required | DSN of the ProxySQL admin interface in the [go-sql-driver/mysql format](https://github.com/go-sql-driver/mysql#dsn-data-source-name), e.g. `radmin:radmin@tcp(127.0.0.1:6032)/stats`. A connect timeout of 5s is added unless the DSN sets `timeout` |
| `METRICS_PORT` | `9032` | Port of the HTTP server |
| `LISTEN_ADDRESS` | all interfaces | Address the HTTP server binds to, e.g. `127.0.0.1` |
| `COLLECT_INTERVAL` | `9s` | How often the statistics are read, a Go duration of at least `1s` |
| `QUERY_DIGEST_LIMIT` | `10` | How many digests are exported, the most executed ones first |
| `INCLUDE_QUERY_PATTERN` | none | Export only digests that match one of these patterns, see [Query digest filters](#query-digest-filters) |
| `EXCLUDE_QUERY_PATTERN` | none | Don't export digests that match one of these patterns |
| `DEBUG` | off | `1`, `true` or `enabled` logs every collection and query |

The exporter doesn't need ProxySQL to start: it serves `/metrics` with `proxysql_up 0` until ProxySQL is reachable,
and recovers on its own when ProxySQL restarts. An invalid configuration stops it with exit status 1 and a message
that names the variable.

### Query digest filters

`INCLUDE_QUERY_PATTERN` and `EXCLUDE_QUERY_PATTERN` take a comma-separated list of SQL `LIKE` patterns that are
matched against `digest_text`: `%` matches any sequence of characters and `_` one character. Matching ignores the
case of ASCII letters. The patterns may be wrapped in single quotes.

```sh
INCLUDE_QUERY_PATTERN="'select %', 'insert%'"
EXCLUDE_QUERY_PATTERN="'start tran%', 'set names%', 'commit%', 'select %table_name'"
```

A digest is exported when it matches at least one include pattern (any digest when there are none) and no exclude
pattern. The filter is applied before `QUERY_DIGEST_LIMIT`. A pattern is always matched as text: quotes inside it
are escaped and can't change the query. Patterns can't contain commas.

### ProxySQL admin user

The exporter needs a user of `admin-admin_credentials`: the users of `admin-stats_credentials` can't read
`runtime_mysql_replication_hostgroups`. ProxySQL accepts the default `admin` user only from localhost, so a sidecar
in the ProxySQL pod can use it, while an exporter in another pod or host needs one more admin user. The variable
holds all admin users separated by `;`, so append the new one to the current value instead of replacing it:

```sql
-- on the ProxySQL admin interface
SELECT variable_value FROM global_variables WHERE variable_name = 'admin-admin_credentials';
-- keep every user from the result and append the exporter
UPDATE global_variables SET variable_value = variable_value || ';exporter:change-me'
 WHERE variable_name = 'admin-admin_credentials';
LOAD ADMIN VARIABLES TO RUNTIME;
SAVE ADMIN VARIABLES TO DISK;
```

The exporter only runs `SELECT` statements on `stats.stats_mysql_connection_pool`, `stats.stats_mysql_query_digest`,
`stats.stats_mysql_commands_counters` and `runtime_mysql_replication_hostgroups`.

## Endpoints

| Path | Description |
| --- | --- |
| `/metrics` | Prometheus metrics |
| `/health` | Always `200 ok` while the process serves HTTP; ProxySQL being down shows in `proxysql_up`, not here |
| `/` | A page with a link to `/metrics` |

## Metrics

All ProxySQL metrics are gauges with the values of the last collection. A series that disappears from a ProxySQL
table (a removed backend server, a digest that left the top list) disappears from `/metrics` with the next
collection. When a collection of a table fails, its series are dropped until it succeeds again.

### Exporter

| Metric | Description |
| --- | --- |
| `proxysql_up` | `1` when the last collection of every table succeeded, `0` otherwise |
| `proxysql_exporter_collect_errors_total{collector}` | Failed collections by collector: `connection_pool`, `query_digest`, `command_counters` |
| `proxysql_exporter_last_collect_duration_seconds` | Duration of the last collection |
| `proxysql_exporter_build_info{version,goversion}` | Always `1` |

The Go runtime (`go_*`) and process (`process_*`) metrics are exported as well.

### Connection pool

Labels: `hostgroup`, `srv_host`, `srv_port`, `status`. `hostgroup` is the `comment` of the replication hostgroup
when the hostgroup is a writer or reader hostgroup of one, and the hostgroup number otherwise. The rows of a server
in the writer and the reader hostgroup are summed; the latency is the highest of them.

| Metric | Column | Description |
| --- | --- | --- |
| `proxysql_conn_used` | `ConnUsed` | Connections currently used to send queries to the backend |
| `proxysql_conn_free` | `ConnFree` | Connections currently free, kept open to save the cost of a new one |
| `proxysql_conn_ok` | `ConnOK` | Connections established successfully |
| `proxysql_conn_error` | `ConnERR` | Connections that could not be established |
| `proxysql_queries` | `Queries` | Queries routed to the backend |
| `proxysql_sent_bytes` | `Bytes_data_sent` | Data sent to the backend, without packet headers |
| `proxysql_recv_bytes` | `Bytes_data_recv` | Data received from the backend, without packet headers, OK/ERR packets and field descriptions |
| `proxysql_latency_us` | `Latency_us` | Current ping time in microseconds, as reported by the monitor |

### Query digest

Labels: `hostgroup` (as for the connection pool), `schemaname`, `digest`, `digest_text`. Only the
`QUERY_DIGEST_LIMIT` most executed digests are exported, see [Query digest filters](#query-digest-filters).

| Metric | Description |
| --- | --- |
| `proxysql_query_count_total` | How many times the query was executed, with any parameter values |
| `proxysql_query_min_time` | The shortest execution time in microseconds |
| `proxysql_query_max_time` | The longest execution time in microseconds |

`proxysql_query_count_total` is a gauge despite its name: ProxySQL resets the digest table on
`SELECT * FROM stats_mysql_query_digest_reset`, so the value can go down.

### Command counters

Label: `command` (`SELECT`, `INSERT`, `UPDATE`, ...). Only commands that were executed at least once are exported.

| Metric | Description |
| --- | --- |
| `proxysql_command_total_time_us` | Total time spent executing commands of the type, in microseconds |
| `proxysql_command_total_cnt` | Number of commands of the type executed |
| `proxysql_command_cnt_100us` | Commands that took up to 100µs |
| `proxysql_command_cnt_500us` | Commands that took 100µs to 500µs |
| `proxysql_command_cnt_1ms` | Commands that took 500µs to 1ms |
| `proxysql_command_cnt_5ms` | Commands that took 1ms to 5ms |
| `proxysql_command_cnt_10ms` | Commands that took 5ms to 10ms |
| `proxysql_command_cnt_50ms` | Commands that took 10ms to 50ms |
| `proxysql_command_cnt_100ms` | Commands that took 50ms to 100ms |
| `proxysql_command_cnt_500ms` | Commands that took 100ms to 500ms |
| `proxysql_command_cnt_1s` | Commands that took 500ms to 1s |
| `proxysql_command_cnt_5s` | Commands that took 1s to 5s |
| `proxysql_command_cnt_10s` | Commands that took 5s to 10s |
| `proxysql_command_cnt_infs` | Commands that took more than 10s |

## Security

- `MYSQL_DSN` contains the password of a ProxySQL admin user: keep it in a secret. The exporter never logs it.
- The ProxySQL admin interface has no read-only users that the exporter can use, see
  [ProxySQL admin user](#proxysql-admin-user): use a dedicated user with a strong password, and reach the admin
  interface over localhost or the cluster network only.
- `/metrics` has no authentication and exposes query digests, which may contain table and column names. Don't expose
  the port outside the cluster network, or bind it to localhost with `LISTEN_ADDRESS=127.0.0.1`.
- Release images and binaries are signed and attested, see [SECURITY.md](SECURITY.md) for how to verify them
  and how to report a vulnerability privately.

## Development

```sh
make test        # unit tests with the race detector
make fuzz        # fuzz tests, 30s each
make lint        # golangci-lint
make vuln        # govulncheck
make e2e         # end-to-end tests against a real ProxySQL in Docker (needs Docker)
make docker-build
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full workflow and [test/README.md](test/README.md) for the tests.

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md)
first. Report security issues privately, see [SECURITY.md](SECURITY.md).

## Maintainers

- Slava L. ([@slucheninov](https://github.com/slucheninov)), <slucheninov@gmail.com>

## License

Apache License 2.0, see [LICENSE](LICENSE).
