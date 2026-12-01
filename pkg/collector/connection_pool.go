package collector

import "context"

// connectionPoolQuery reads stats_mysql_connection_pool. The hostgroup is
// replaced with the comment of its replication hostgroup when there is one. A
// server is usually in both the writer and the reader hostgroup: its rows are
// summed, the latency is the highest one.
const connectionPoolQuery = `
select ifnull(hg.comment, cast(cp.hostgroup as char)) as hostgroup,
       cp.srv_host,
       cp.srv_port,
       cp.status,
       sum(cp.ConnUsed),
       sum(cp.ConnFree),
       sum(cp.ConnOK),
       sum(cp.ConnERR),
       sum(cp.Queries),
       sum(cp.Bytes_data_sent),
       sum(cp.Bytes_data_recv),
       max(cp.Latency_us)
  from stats.stats_mysql_connection_pool cp
  left join runtime_mysql_replication_hostgroups hg
    on (cp.hostgroup = hg.writer_hostgroup or cp.hostgroup = hg.reader_hostgroup)
 group by ifnull(hg.comment, cast(cp.hostgroup as char)), cp.srv_host, cp.srv_port, cp.status`

// ConnectionPool exposes stats.stats_mysql_connection_pool: connections,
// queries and traffic per backend server and hostgroup.
type ConnectionPool struct {
	*table
}

// NewConnectionPool returns the connection pool collector.
func NewConnectionPool() *ConnectionPool {
	return &ConnectionPool{newTable("connection_pool",
		[]string{"hostgroup", "srv_host", "srv_port", "status"},
		[]metricSpec{
			{"proxysql_conn_used", "How many connections are currently used by ProxySQL for sending queries to the backend server"},
			{"proxysql_conn_free", "How many connections are currently free. They are kept open in order to minimize the time cost of sending a query to the backend server"},
			{"proxysql_conn_ok", "How many connections were established successfully"},
			{"proxysql_conn_error", "How many connections were not established successfully"},
			{"proxysql_queries", "The number of queries routed towards this particular backend server"},
			{"proxysql_sent_bytes", "The amount of data sent to the backend. This does not include metadata (packets headers)"},
			{"proxysql_recv_bytes", "The amount of data received from the backend. This does not include metadata (packets headers, OK/ERR packets, fields description, etc)"},
			{"proxysql_latency_us", "The current ping time in microseconds, as reported from Monitor"},
		})}
}

// Update implements Collector.
func (c *ConnectionPool) Update(ctx context.Context, db Querier) error {
	return c.load(ctx, db, connectionPoolQuery)
}
