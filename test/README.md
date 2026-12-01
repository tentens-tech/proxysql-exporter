# Tests

```sh
make test                    # unit tests: race detector, writes coverage.out
make fuzz                    # fuzz tests, 30s each
make lint                    # golangci-lint
make e2e                     # end-to-end tests in docker (about a minute)
make e2e SUITES="metrics outage"  # selected e2e suites
test/e2e/run.sh -l           # list the e2e suites
```

## Unit tests

`go test -race ./...` (what `make test` runs). They live next to the code in `pkg/` and cover the configuration,
the collectors against [go-sqlmock](https://github.com/DATA-DOG/go-sqlmock), the collection loop and the HTTP
handler. Needs only Go.

The fuzz tests in `pkg/collector` check that the query digest patterns can never end their string literal and
change the query.

## End-to-end tests

[`e2e/run.sh`](e2e/run.sh) tests the real docker image the way it is deployed, against a real ProxySQL. Needs
docker, bash and network access to pull images. It works on Linux and on Docker Desktop for macOS.

What it does:

1. Builds the image from [`deployment/docker/Dockerfile`](../deployment/docker/Dockerfile) (`proxysql-exporter:e2e`)
   and a tools image ([`e2e/tools.Dockerfile`](e2e/tools.Dockerfile): `curl` and the MariaDB client).
2. Starts MariaDB and ProxySQL with [`e2e/proxysql.cnf`](e2e/proxysql.cnf): one backend in the hostgroups 10 and 20,
   which form the replication hostgroup `e2e-cluster`, and in hostgroup 30, which has no comment. Both images are
   pinned by digest in `run.sh` (`PROXYSQL_IMG`, `MARIADB_IMG`; Dependabot does not update them). Then it runs a few
   queries through ProxySQL, so the statistics tables have rows.
3. For every case starts the exporter like in production (read-only root filesystem, non-root, `--cap-drop ALL`,
   `no-new-privileges`) together with a *tools* container that shares its network namespace and reads `/metrics`
   with `curl`, like a second container in the same pod.
4. Asserts on the `/metrics` page, the logs and the exit code.
5. Removes everything on exit (containers, network), also on failure or Ctrl-C.

### Suites

| Suite | What it checks |
| --- | --- |
| `image` | non-root uid, exposed port, OCI labels, no shell, `-version` |
| `config` | a missing or invalid `MYSQL_DSN` and an invalid `METRICS_PORT` stop the exporter with exit code 1, the password is not logged; `METRICS_PORT` |
| `metrics` | `/health`, `/`, self-metrics; connection pool with the replication hostgroup comment and with a hostgroup number, the writer and reader rows summed, latency from the monitor; query digest counts and times; command counters and their buckets; new queries show up with the next collection |
| `patterns` | `INCLUDE_QUERY_PATTERN` and `EXCLUDE_QUERY_PATTERN`; a pattern with quotes is matched literally and doesn't break the query |
| `limit` | `QUERY_DIGEST_LIMIT` |
| `outage` | ProxySQL stops: `proxysql_up 0`, errors counted, stale series dropped, the password is not logged; an exporter started while ProxySQL is down; both recover when ProxySQL is back |
| `shutdown` | SIGTERM and SIGINT exit with code 0 |

### Environment

| Variable | Meaning |
| --- | --- |
| `E2E_IMAGE` | image under test, default `proxysql-exporter:e2e` (built from the working tree unless `E2E_NO_BUILD` is set) |
| `E2E_NO_BUILD=1` | skip building, use the existing `E2E_IMAGE` and tools images |
| `E2E_KEEP=1` | keep containers and the network for debugging |
| `E2E_LOGDIR` | where the exporter and ProxySQL logs are saved, default `test/e2e/.logs` |

A failed check prints the regular expression that was expected and the lines the exporter actually exposes for that
metric.

### Adding a case

Add a `suite_<name>` function to `run.sh` and the name to `SUITES`. Helpers: `start <name> [docker run args]`,
`sql <statement>` (through ProxySQL as the `app` user), `admin <statement>` (on the admin interface),
`has <regex>` / `lacks <regex>` / `count <regex>` for `/metrics`, `has_log <text>`, `check`, `waitcheck` (retries:
the exporter collects every second in the tests) and `finish`.
