package collector

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func newMock(t *testing.T) (sqlmock.Sqlmock, Querier) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return mock, db
}

func TestConnectionPool(t *testing.T) {
	mock, db := newMock(t)
	cols := []string{"hostgroup", "srv_host", "srv_port", "status", "ConnUsed", "ConnFree", "ConnOK", "ConnERR",
		"Queries", "Bytes_data_sent", "Bytes_data_recv", "Latency_us"}
	mock.ExpectQuery(regexp.QuoteMeta("from stats.stats_mysql_connection_pool cp")).WillReturnRows(
		sqlmock.NewRows(cols).
			AddRow("main-cluster", "10.0.0.1", 3306, "ONLINE", 2, 8, 10, 1, 1000, 2048, 4096, 350).
			AddRow("30", "10.0.0.2", 3306, "SHUNNED", 0, 0, 3, 7, 0, 0, 0, 0))

	c := NewConnectionPool()
	if err := c.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	want := `
# HELP proxysql_conn_used How many connections are currently used by ProxySQL for sending queries to the backend server
# TYPE proxysql_conn_used gauge
proxysql_conn_used{hostgroup="30",srv_host="10.0.0.2",srv_port="3306",status="SHUNNED"} 0
proxysql_conn_used{hostgroup="main-cluster",srv_host="10.0.0.1",srv_port="3306",status="ONLINE"} 2
# HELP proxysql_latency_us The current ping time in microseconds, as reported from Monitor
# TYPE proxysql_latency_us gauge
proxysql_latency_us{hostgroup="30",srv_host="10.0.0.2",srv_port="3306",status="SHUNNED"} 0
proxysql_latency_us{hostgroup="main-cluster",srv_host="10.0.0.1",srv_port="3306",status="ONLINE"} 350
# HELP proxysql_recv_bytes The amount of data received from the backend. This does not include metadata (packets headers, OK/ERR packets, fields description, etc)
# TYPE proxysql_recv_bytes gauge
proxysql_recv_bytes{hostgroup="30",srv_host="10.0.0.2",srv_port="3306",status="SHUNNED"} 0
proxysql_recv_bytes{hostgroup="main-cluster",srv_host="10.0.0.1",srv_port="3306",status="ONLINE"} 4096
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want),
		"proxysql_conn_used", "proxysql_latency_us", "proxysql_recv_bytes"); err != nil {
		t.Error(err)
	}
	if n := testutil.CollectAndCount(c); n != 16 {
		t.Errorf("series: got %d, want 16 (2 rows x 8 metrics)", n)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCommandCounters(t *testing.T) {
	mock, db := newMock(t)
	cols := []string{"Command", "Total_Time_us", "Total_cnt", "cnt_100us", "cnt_500us", "cnt_1ms", "cnt_5ms",
		"cnt_10ms", "cnt_50ms", "cnt_100ms", "cnt_500ms", "cnt_1s", "cnt_5s", "cnt_10s", "cnt_INFs"}
	mock.ExpectQuery(regexp.QuoteMeta("from stats.stats_mysql_commands_counters")).WillReturnRows(
		sqlmock.NewRows(cols).AddRow("SELECT", 123456, 42, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12))

	c := NewCommandCounters()
	if err := c.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	want := `
# HELP proxysql_command_cnt_100ms The number of commands of the given type whose execution within 100 milliseconds, but exceeded 50 milliseconds
# TYPE proxysql_command_cnt_100ms gauge
proxysql_command_cnt_100ms{command="SELECT"} 7
# HELP proxysql_command_cnt_infs The number of commands of the given type whose execution exceeded 10 seconds
# TYPE proxysql_command_cnt_infs gauge
proxysql_command_cnt_infs{command="SELECT"} 12
# HELP proxysql_command_total_cnt The total number of commands of that type executed
# TYPE proxysql_command_total_cnt gauge
proxysql_command_total_cnt{command="SELECT"} 42
# HELP proxysql_command_total_time_us The total time spent executing commands of that type, in microseconds
# TYPE proxysql_command_total_time_us gauge
proxysql_command_total_time_us{command="SELECT"} 123456
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "proxysql_command_cnt_100ms",
		"proxysql_command_cnt_infs", "proxysql_command_total_cnt", "proxysql_command_total_time_us"); err != nil {
		t.Error(err)
	}
	if n := testutil.CollectAndCount(c); n != 14 {
		t.Errorf("series: got %d, want 14", n)
	}
}

var digestCols = []string{"hostgroup", "schemaname", "digest", "digest_text", "count_star", "min_time", "max_time"}

func TestQueryDigest(t *testing.T) {
	mock, db := newMock(t)
	mock.ExpectQuery(regexp.QuoteMeta("limit 5")).WillReturnRows(
		sqlmock.NewRows(digestCols).
			AddRow("main-cluster", "app", "0x1", "SELECT * FROM t WHERE id=?", 100, 10, 2000).
			// invalid UTF-8: a digest text cut in the middle of a character
			AddRow("main-cluster", "app", "0x2", "SELECT 'caf\xc3", 5, 1, 2).
			// NULL values are exposed as 0
			AddRow("main-cluster", nil, "0x3", "COMMIT", 1, nil, nil))

	c := NewQueryDigest(nil, nil, 5)
	if err := c.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	want := `
# HELP proxysql_query_count_total The total number of times the query has been executed (with different values for the parameters)
# TYPE proxysql_query_count_total gauge
proxysql_query_count_total{digest="0x1",digest_text="SELECT * FROM t WHERE id=?",hostgroup="main-cluster",schemaname="app"} 100
proxysql_query_count_total{digest="0x2",digest_text="SELECT 'caf` + "\uFFFD" + `",hostgroup="main-cluster",schemaname="app"} 5
proxysql_query_count_total{digest="0x3",digest_text="COMMIT",hostgroup="main-cluster",schemaname=""} 1
# HELP proxysql_query_max_time The maximal time in microseconds spent executing a query of this type
# TYPE proxysql_query_max_time gauge
proxysql_query_max_time{digest="0x1",digest_text="SELECT * FROM t WHERE id=?",hostgroup="main-cluster",schemaname="app"} 2000
proxysql_query_max_time{digest="0x2",digest_text="SELECT 'caf` + "\uFFFD" + `",hostgroup="main-cluster",schemaname="app"} 2
proxysql_query_max_time{digest="0x3",digest_text="COMMIT",hostgroup="main-cluster",schemaname=""} 0
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want),
		"proxysql_query_count_total", "proxysql_query_max_time"); err != nil {
		t.Error(err)
	}
}

func TestDuplicateRowsAreMerged(t *testing.T) {
	// A hostgroup that is in two replication hostgroups with the same comment
	// gives the same labels twice; the scrape must not fail.
	mock, db := newMock(t)
	mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).
		AddRow("c", "s", "0x1", "SELECT ?", 1, 1, 1).
		AddRow("c", "s", "0x1", "SELECT ?", 2, 2, 2))
	c := NewQueryDigest(nil, nil, 0)
	if err := c.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	want := `
# HELP proxysql_query_count_total The total number of times the query has been executed (with different values for the parameters)
# TYPE proxysql_query_count_total gauge
proxysql_query_count_total{digest="0x1",digest_text="SELECT ?",hostgroup="c",schemaname="s"} 2
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "proxysql_query_count_total"); err != nil {
		t.Error(err)
	}
}

func TestSeriesDisappear(t *testing.T) {
	mock, db := newMock(t)
	mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).
		AddRow("c", "s", "0x1", "SELECT 1", 1, 1, 1).
		AddRow("c", "s", "0x2", "SELECT 2", 1, 1, 1))
	mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).
		AddRow("c", "s", "0x2", "SELECT 2", 3, 1, 1))
	c := NewQueryDigest(nil, nil, 0)
	ctx := context.Background()
	if err := c.Update(ctx, db); err != nil {
		t.Fatal(err)
	}
	if n := testutil.CollectAndCount(c); n != 6 {
		t.Fatalf("first run: got %d series, want 6", n)
	}
	if err := c.Update(ctx, db); err != nil {
		t.Fatal(err)
	}
	if n := testutil.CollectAndCount(c); n != 3 {
		t.Errorf("second run: got %d series, want 3: the digest that left the table is still exposed", n)
	}
	c.Clear()
	if n := testutil.CollectAndCount(c); n != 0 {
		t.Errorf("after Clear: got %d series, want 0", n)
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("query", func(t *testing.T) {
		mock, db := newMock(t)
		mock.ExpectQuery(".").WillReturnError(errors.New("boom"))
		err := NewCommandCounters().Update(ctx, db)
		if err == nil || !strings.Contains(err.Error(), "command_counters: query: boom") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("scan", func(t *testing.T) {
		mock, db := newMock(t)
		mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows([]string{"Command"}).AddRow("SELECT"))
		err := NewCommandCounters().Update(ctx, db)
		if err == nil || !strings.Contains(err.Error(), "scan") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("not a number", func(t *testing.T) {
		mock, db := newMock(t)
		mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).AddRow("c", "s", "0x1", "q", "x", 1, 1))
		if err := NewQueryDigest(nil, nil, 0).Update(ctx, db); err == nil {
			t.Error("want an error")
		}
	})

	t.Run("rows", func(t *testing.T) {
		mock, db := newMock(t)
		mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).
			AddRow("c", "s", "0x1", "q", 1, 1, 1).
			RowError(0, errors.New("broken")))
		err := NewQueryDigest(nil, nil, 0).Update(ctx, db)
		if err == nil || !strings.Contains(err.Error(), "rows: broken") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("failed update keeps the snapshot", func(t *testing.T) {
		mock, db := newMock(t)
		mock.ExpectQuery(".").WillReturnRows(sqlmock.NewRows(digestCols).AddRow("c", "s", "0x1", "q", 1, 1, 1))
		mock.ExpectQuery(".").WillReturnError(errors.New("boom"))
		c := NewQueryDigest(nil, nil, 0)
		_ = c.Update(ctx, db)
		_ = c.Update(ctx, db)
		if n := testutil.CollectAndCount(c); n != 3 {
			t.Errorf("got %d series, want 3", n)
		}
	})
}

func TestDescribe(t *testing.T) {
	for _, c := range []Collector{NewConnectionPool(), NewCommandCounters(), NewQueryDigest(nil, nil, 0)} {
		reg := prometheus.NewPedanticRegistry()
		if err := reg.Register(c); err != nil {
			t.Errorf("%s: %v", c.Name(), err)
		}
	}
}
