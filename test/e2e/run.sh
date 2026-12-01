#!/usr/bin/env bash
# End-to-end tests of proxysql-exporter in docker, against a real ProxySQL
# with a MariaDB backend.
#
#   test/e2e/run.sh                  # all suites
#   test/e2e/run.sh metrics outage   # selected suites
#   test/e2e/run.sh -l               # list suites
#
# Env: E2E_IMAGE      image under test (default proxysql-exporter:e2e)
#      E2E_NO_BUILD=1 reuse the images instead of building them
#      E2E_KEEP=1     keep containers and the network after the run
#      E2E_LOGDIR     where container logs are saved (default test/e2e/.logs)
#
# Every exporter runs like in production (read-only root filesystem, non-root,
# no capabilities) next to a "tools" container that shares its network
# namespace, reads /metrics with curl and sends queries through ProxySQL with
# the MariaDB client, like a second container in the same pod.
#
# Checks pass single-quoted commands to eval on purpose (SC2016), and helpers
# defined inside suites are only called through check/waitcheck (SC2317, SC2329).
# shellcheck disable=SC2016,SC2317,SC2329
set -euo pipefail

REPO=$(cd "$(dirname "$0")/../.." && pwd)
E2E=$REPO/test/e2e
IMG=${E2E_IMAGE:-proxysql-exporter:e2e}
TIMG=proxysql-exporter-e2e-tools:latest
LOGDIR=${E2E_LOGDIR:-$E2E/.logs}
SUITES=(image config metrics patterns limit outage shutdown)

# Third-party images, pinned by digest. Dependabot does not scan this script,
# so they only change on purpose. To update, resolve the new digests with
#   docker buildx imagetools inspect proxysql/proxysql:<version>
#   docker buildx imagetools inspect mariadb:<version>
PROXYSQL_IMG=proxysql/proxysql:3.0.13@sha256:47b19a57ab09a6d7b22645d43f4394d9d69aa707bb0b3d9c7116323044a80c8f
MARIADB_IMG=mariadb:11.4@sha256:3142de550b6cd60c30636e2b260eb2f923fe10a5675e88dc86a8ea09eacda8c5

# Unique prefix, so concurrent runs don't collide
RUN=pe-e2e-$$
NET=$RUN-net
PROXYSQL=$RUN-proxysql
MARIADB=$RUN-mariadb
DSN='radmin:radmin@tcp(proxysql:6032)/stats'
PASS=0
FAIL=0
FAILED=()
SUITE=
CUR=
LAST_RE=

# ---------------------------------------------------------------- helpers

ok()  { echo "  PASS: $*"; PASS=$((PASS + 1)); }
bad() {
  echo "  FAIL: $*"; FAIL=$((FAIL + 1)); FAILED+=("$SUITE: $*")
  # show what the exporter exposes for the metric that was checked last
  if [ -n "$LAST_RE" ] && [ -n "$CUR" ]; then
    local stem=${LAST_RE#^}; stem=${stem%%[\\{ ]*}
    echo "    expected: $LAST_RE"
    echo "    actual:   $(metrics 2>&1 | grep -F -- "$stem" | tr '\n' '|')"
  fi
}
# check <desc> <command...>
check() {
  local desc=$1; shift
  if "$@" >/dev/null 2>&1; then ok "$desc"; else bad "$desc"; fi
}
# waitcheck <desc> <seconds> <command...>: retry the command every half second
waitcheck() {
  local desc=$1 secs=$2 i; shift 2
  for ((i = 0; i < secs * 2; i++)); do
    if "$@" >/dev/null 2>&1; then ok "$desc"; return; fi
    sleep 0.5
  done
  bad "$desc"
}

# All helpers act on the current exporter $CUR and its tools container $CUR-tools
tools()    { docker exec "$CUR-tools" "$@"; }
# metrics: the /metrics page of the current exporter
# (requests time out, so a hanging exporter fails a check instead of blocking it)
metrics()  { tools curl -sf -m 5 localhost:9032/metrics; }
# has <regex>: the /metrics page has a line matching the extended regex
has()      { LAST_RE=$1; metrics | grep -E -- "$1"; }
# lacks <regex>: /metrics was read and has no line matching the regex
lacks()    { LAST_RE=$1; local m; m=$(metrics) || return 1; ! grep -E -- "$1" <<<"$m"; }
# count <regex>: the number of /metrics lines matching the regex, fails
# (prints nothing) when /metrics can't be read
count()    { local m; m=$(metrics) || return 1; grep -cE -- "$1" <<<"$m" || true; }
http_code() { tools curl -s -m 5 -o /dev/null -w '%{http_code}' "$@"; }
# code <expected> <curl args...>
code()     { [ "$(http_code "${@:2}")" = "$1" ]; }
logs()     { docker logs "$CUR" 2>&1; }
has_log()  { logs | grep -F -- "$1"; }
running()  { [ "$(docker inspect -f '{{.State.Running}}' "$CUR" 2>/dev/null)" = true ]; }
stopped()  { ! running; }
exit_code() { [ "$(docker inspect -f '{{.State.ExitCode}}' "$CUR")" = "$1" ]; }
# sql <statement>: run a statement through the ProxySQL MySQL interface as app
sql()      { docker run --rm --network "$NET" --label e2e.run="$RUN" "$TIMG" \
               mariadb -h proxysql -P 6033 -u app -papp --skip-ssl app -e "$1"; }
# admin <statement>: run a statement on the ProxySQL admin interface
admin()    { docker run --rm --network "$NET" --label e2e.run="$RUN" "$TIMG" \
               mariadb -h proxysql -P 6032 -u radmin -pradmin --skip-ssl -N -e "$1"; }

# start <name> [-e VAR=value...]
# Starts a hardened exporter with the e2e DSN and the tools container that
# shares its network namespace. More docker run arguments (environment) can be
# given. Sets $CUR.
start() {
  CUR=$RUN-$1; shift
  LAST_RE=  # a failure report shows the metric of this exporter only
  docker run -d --name "$CUR" --network "$NET" --label e2e.run="$RUN" \
    --read-only --cap-drop ALL --security-opt no-new-privileges \
    -e MYSQL_DSN="$DSN" -e COLLECT_INTERVAL=1s "$@" "$IMG" >/dev/null
  docker run -d --name "$CUR-tools" --network "container:$CUR" --label e2e.run="$RUN" \
    "$TIMG" sleep 3600 >/dev/null
}
# finish: save the logs and remove the exporter and the tools
finish() {
  mkdir -p "$LOGDIR"
  docker logs "$CUR" >"$LOGDIR/$CUR.log" 2>&1 || true
  [ -n "${E2E_KEEP:-}" ] && return 0
  docker rm -f "$CUR-tools" "$CUR" >/dev/null 2>&1 || true
}

cleanup() {
  local rc=$?
  trap - EXIT INT TERM
  mkdir -p "$LOGDIR"
  docker logs "$PROXYSQL" >"$LOGDIR/$PROXYSQL.log" 2>&1 || true
  if [ -z "${E2E_KEEP:-}" ]; then
    # shellcheck disable=SC2046
    docker rm -f $(docker ps -aq --filter "label=e2e.run=$RUN") >/dev/null 2>&1 || true
    docker network rm "$NET" >/dev/null 2>&1 || true
  fi
  exit "$rc"
}

# stack: MariaDB and ProxySQL, shared by all suites, plus some traffic so the
# statistics tables have rows
stack() {
  echo "== start ProxySQL and MariaDB"
  docker run -d --name "$MARIADB" --network "$NET" --network-alias mysql --label e2e.run="$RUN" \
    -e MARIADB_ROOT_PASSWORD=root -e MARIADB_DATABASE=app -e MARIADB_USER=app -e MARIADB_PASSWORD=app \
    "$MARIADB_IMG" >/dev/null
  docker run -d --name "$PROXYSQL" --network "$NET" --network-alias proxysql --label e2e.run="$RUN" \
    -v "$E2E/proxysql.cnf:/etc/proxysql.cnf:ro" \
    "$PROXYSQL_IMG" >/dev/null

  local i
  for ((i = 0; i < 120; i++)); do
    sql 'select 1' >/dev/null 2>&1 && break
    sleep 1
  done
  sql 'select 1' >/dev/null || { echo "ProxySQL doesn't route queries to MariaDB" >&2; exit 1; }
  sql 'create table if not exists t (id int primary key, v varchar(32))'
  sql "insert into t values (1, 'a'), (2, 'b'), (3, 'c')"
  for i in 1 2 3 4 5; do
    sql "select * from t where id = $i" >/dev/null
  done
  sql "update t set v = 'x' where id = 1"
  sql 'select sleep(0.01)' >/dev/null
}

# ---------------------------------------------------------------- suites

suite_image() {
  check "runs as 1010:1010" eval '[ "$(docker image inspect -f "{{.Config.User}}" "$IMG")" = 1010:1010 ]'
  check "exposes 9032" eval 'docker image inspect -f "{{json .Config.ExposedPorts}}" "$IMG" | grep -q 9032/tcp'
  check "OCI source label" eval 'docker image inspect -f "{{index .Config.Labels \"org.opencontainers.image.source\"}}" "$IMG" | grep -q /proxysql-exporter'
  check "OCI license label" eval '[ "$(docker image inspect -f "{{index .Config.Labels \"org.opencontainers.image.licenses\"}}" "$IMG")" = Apache-2.0 ]'
  check "no shell in the image" eval '! docker run --rm --entrypoint /bin/sh "$IMG" -c true'
  check "-version prints the version" eval 'docker run --rm "$IMG" -version | grep -E "^(v[0-9]|dev)"'
}

suite_config() {
  CUR=$RUN-no-dsn
  docker run -d --name "$CUR" --label e2e.run="$RUN" --read-only "$IMG" >/dev/null
  waitcheck "no MYSQL_DSN: exits" 10 stopped
  check "no MYSQL_DSN: exit code 1" exit_code 1
  check "no MYSQL_DSN: says why" has_log 'MYSQL_DSN is not set'
  docker rm -f "$CUR" >/dev/null

  CUR=$RUN-bad-dsn
  docker run -d --name "$CUR" --label e2e.run="$RUN" --read-only -e MYSQL_DSN='radmin:topsecret@proxysql:6032' "$IMG" >/dev/null
  waitcheck "invalid MYSQL_DSN: exits" 10 stopped
  check "invalid MYSQL_DSN: exit code 1" exit_code 1
  check "invalid MYSQL_DSN: says why" has_log 'MYSQL_DSN is not a valid DSN'
  check "invalid MYSQL_DSN: the password is not logged" eval '! has_log topsecret'
  docker rm -f "$CUR" >/dev/null

  CUR=$RUN-bad-port
  docker run -d --name "$CUR" --label e2e.run="$RUN" --read-only -e MYSQL_DSN="$DSN" -e METRICS_PORT=http "$IMG" >/dev/null
  waitcheck "invalid METRICS_PORT: exits" 10 stopped
  check "invalid METRICS_PORT: exit code 1" exit_code 1
  docker rm -f "$CUR" >/dev/null

  start port -e METRICS_PORT=9100
  waitcheck "METRICS_PORT=9100 is used" 15 eval 'tools curl -sf -m 5 localhost:9100/metrics | grep -q "^proxysql_up 1"'
  finish
}

suite_metrics() {
  start metrics
  waitcheck "proxysql_up is 1" 30 has '^proxysql_up 1$'
  check "/health" eval '[ "$(tools curl -sf -m 5 localhost:9032/health)" = ok ]'
  check "/ links to /metrics" eval 'tools curl -sf -m 5 localhost:9032/ | grep -q "href=\"/metrics\""'
  check "unknown path is 404" code 404 localhost:9032/nope
  check "build info" has '^proxysql_exporter_build_info\{goversion="go1\.[0-9.]+",version="[^"]+"\} 1$'
  check "no collection errors" has '^proxysql_exporter_collect_errors_total\{collector="query_digest"\} 0$'
  check "collection duration" has '^proxysql_exporter_last_collect_duration_seconds [0-9.e+-]+$'
  check "Go runtime metrics" has '^go_goroutines '
  check "process metrics" has '^process_resident_memory_bytes '

  # connection pool: the replication hostgroup comment replaces 10 and 20, the
  # rows of the writer and the reader hostgroup are summed
  local writer='hostgroup="e2e-cluster",srv_host="mysql",srv_port="3306",status="ONLINE"'
  check "conn pool: hostgroup is the replication hostgroup comment" has "^proxysql_conn_ok\{$writer\} [1-9]"
  check "conn pool: hostgroup without a comment keeps its number" has '^proxysql_conn_ok\{hostgroup="30",srv_host="mysql",srv_port="3306",status="[A-Z_]+"\} [0-9]+$'
  check "conn pool: queries" has "^proxysql_queries\{$writer\} [1-9]"
  check "conn pool: sent bytes" has "^proxysql_sent_bytes\{$writer\} [1-9]"
  check "conn pool: received bytes" has "^proxysql_recv_bytes\{$writer\} [1-9]"
  check "conn pool: used and free" eval 'has "^proxysql_conn_used\{$writer\} " && has "^proxysql_conn_free\{$writer\} "'
  check "conn pool: errors" has "^proxysql_conn_error\{$writer\} "
  waitcheck "conn pool: latency from the monitor" 20 has "^proxysql_latency_us\{$writer\} [1-9]"

  # query digest: the repeated select is one digest
  check "digest: select by id was run 5 times" \
    has '^proxysql_query_count_total\{digest="0x[0-9A-Fa-f]+",digest_text="select \* from t where id = \?",hostgroup="e2e-cluster",schemaname="app"\} 5$'
  check "digest: min and max time" eval \
    'has "^proxysql_query_min_time\{.*digest_text=\"select \\* from t where id = \\?\".*\} " && has "^proxysql_query_max_time\{.*digest_text=\"select \\* from t where id = \\?\".*\} "'
  check "digest: insert" has '^proxysql_query_count_total\{.*digest_text="insert into t values \(\?,\?\),\(\?,\?\),\(\?,\?\)"'
  check "digest: at most 10" eval '[ "$(count "^proxysql_query_count_total\{")" -le 10 ]'

  # command counters; the counters of a ProxySQL thread are merged with a delay
  waitcheck "commands: SELECT total" 20 has '^proxysql_command_total_cnt\{command="SELECT"\} [1-9]'
  waitcheck "commands: INSERT total" 20 has '^proxysql_command_total_cnt\{command="INSERT"\} [1-9]'
  waitcheck "commands: UPDATE total" 20 has '^proxysql_command_total_cnt\{command="UPDATE"\} [1-9]'
  check "commands: time buckets" eval 'has "^proxysql_command_cnt_100ms\{command=\"SELECT\"\} " && has "^proxysql_command_cnt_infs\{command=\"SELECT\"\} 0$"'
  check "commands: only executed ones" lacks '^proxysql_command_total_cnt\{command="DROP_TABLE"\}'

  # new traffic shows up with the next collection
  sql 'select * from t where id = 6' >/dev/null
  waitcheck "digest: new queries are counted" 15 \
    has '^proxysql_query_count_total\{.*digest_text="select \* from t where id = \?".*\} 6$'
  finish
}

suite_patterns() {
  start include -e "INCLUDE_QUERY_PATTERN='select %', 'insert%'" -e "EXCLUDE_QUERY_PATTERN='select sleep%'"
  waitcheck "include: proxysql_up is 1" 30 has '^proxysql_up 1$'
  check "include: select is kept" has '^proxysql_query_count_total\{.*digest_text="select \* from t where id = \?"'
  check "include: insert is kept" has '^proxysql_query_count_total\{.*digest_text="insert into t'
  check "include: update is filtered out" lacks '^proxysql_query_count_total\{.*digest_text="update '
  check "exclude: select sleep is filtered out" lacks '^proxysql_query_count_total\{.*digest_text="select sleep'
  check "include: the patterns are logged" has_log "include patterns: 'select %', 'insert%'"
  finish

  # quotes in a pattern can't change the query: it matches the text literally
  start injection -e "INCLUDE_QUERY_PATTERN=x' or '1'='1"
  waitcheck "quoted pattern: proxysql_up is 1" 30 has '^proxysql_up 1$'
  check "quoted pattern: matches nothing" lacks '^proxysql_query_count_total\{'
  check "quoted pattern: no collection errors" has '^proxysql_exporter_collect_errors_total\{collector="query_digest"\} 0$'
  finish
}

suite_limit() {
  start limit -e QUERY_DIGEST_LIMIT=2
  waitcheck "proxysql_up is 1" 30 has '^proxysql_up 1$'
  check "QUERY_DIGEST_LIMIT=2: two digests" eval '[ "$(count "^proxysql_query_count_total\{")" = 2 ]'
  check "the most executed digest is first" has '^proxysql_query_count_total\{.*digest_text="select \* from t where id = \?"'
  finish
}

suite_outage() {
  # ProxySQL goes away and comes back: the exporter keeps running
  start outage
  waitcheck "proxysql_up is 1" 30 has '^proxysql_up 1$'
  docker stop -t 2 "$PROXYSQL" >/dev/null
  waitcheck "ProxySQL down: proxysql_up is 0" 30 has '^proxysql_up 0$'
  check "ProxySQL down: still serving /metrics" running
  check "ProxySQL down: errors are counted" has '^proxysql_exporter_collect_errors_total\{collector="connection_pool"\} [1-9]'
  check "ProxySQL down: stale series are dropped" lacks '^proxysql_conn_ok\{'
  check "ProxySQL down: the error is logged" has_log 'Collect connection_pool'
  check "ProxySQL down: the password is not logged" eval '! has_log radmin:radmin'

  # an exporter that starts while ProxySQL is down waits for it
  local first=$CUR
  start early
  waitcheck "started without ProxySQL: serving with proxysql_up 0" 30 has '^proxysql_up 0$'

  docker start "$PROXYSQL" >/dev/null
  waitcheck "ProxySQL back: proxysql_up is 1" 60 has '^proxysql_up 1$'
  check "ProxySQL back: conn pool again" has '^proxysql_conn_ok\{hostgroup="e2e-cluster"'
  finish
  CUR=$first
  waitcheck "ProxySQL back: the first exporter recovers too" 30 has '^proxysql_up 1$'
  finish
}

suite_shutdown() {
  start sigterm
  waitcheck "proxysql_up is 1" 30 has '^proxysql_up 1$'
  docker kill -s TERM "$CUR" >/dev/null
  waitcheck "SIGTERM: exits" 10 stopped
  check "SIGTERM: exit code 0" exit_code 0
  check "SIGTERM: logged" has_log 'Shutting down'
  finish

  start sigint
  waitcheck "proxysql_up is 1" 30 has '^proxysql_up 1$'
  docker kill -s INT "$CUR" >/dev/null
  waitcheck "SIGINT: exits" 10 stopped
  check "SIGINT: exit code 0" exit_code 0
  finish
}

# ---------------------------------------------------------------- main

if [ "${1:-}" = -l ]; then printf '%s\n' "${SUITES[@]}"; exit 0; fi
SELECTED=("$@")
[ ${#SELECTED[@]} -eq 0 ] && SELECTED=("${SUITES[@]}")
for s in "${SELECTED[@]}"; do
  case " ${SUITES[*]} " in *" $s "*) ;; *) echo "unknown suite: $s (see -l)" >&2; exit 2 ;; esac
done

trap cleanup EXIT INT TERM
mkdir -p "$LOGDIR"
docker info >/dev/null 2>&1 || { echo "docker is not available" >&2; exit 2; }

if [ -z "${E2E_NO_BUILD:-}" ]; then
  echo "== build $IMG"
  docker build -q -f "$REPO/deployment/docker/Dockerfile" -t "$IMG" "$REPO" >/dev/null
  echo "== build $TIMG"
  docker build -q -f "$E2E/tools.Dockerfile" -t "$TIMG" "$E2E" >/dev/null
fi
docker network create "$NET" >/dev/null
docker pull -q "$PROXYSQL_IMG" >/dev/null
docker pull -q "$MARIADB_IMG" >/dev/null
stack

for SUITE in "${SELECTED[@]}"; do
  echo "== $SUITE"
  "suite_$SUITE"
done

echo
echo "passed: $PASS, failed: $FAIL"
if [ "$FAIL" -gt 0 ]; then
  printf '  FAILED: %s\n' "${FAILED[@]}"
  echo "container logs: $LOGDIR"
  exit 1
fi
