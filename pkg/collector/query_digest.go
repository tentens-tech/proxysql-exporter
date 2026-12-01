package collector

import (
	"context"
	"fmt"
	"strings"
)

// DefaultDigestLimit is the number of digests exposed by default.
const DefaultDigestLimit = 10

// QueryDigest exposes the most executed queries of stats.stats_mysql_query_digest,
// summed over hostgroups with the same replication hostgroup comment.
type QueryDigest struct {
	*table
	query string
}

// NewQueryDigest returns the query digest collector. It exposes the limit most
// executed digests whose text matches one of the include patterns (all digests
// when there are none) and none of the exclude patterns. Patterns use the SQL
// LIKE syntax.
func NewQueryDigest(include, exclude []string, limit int) *QueryDigest {
	if limit <= 0 {
		limit = DefaultDigestLimit
	}
	return &QueryDigest{
		table: newTable("query_digest",
			[]string{"hostgroup", "schemaname", "digest", "digest_text"},
			[]metricSpec{
				{"proxysql_query_count_total", "The total number of times the query has been executed (with different values for the parameters)"},
				{"proxysql_query_min_time", "The minimal time in microseconds spent executing a query of this type"},
				{"proxysql_query_max_time", "The maximal time in microseconds spent executing a query of this type"},
			}),
		query: queryDigestQuery(include, exclude, limit),
	}
}

// Update implements Collector.
func (c *QueryDigest) Update(ctx context.Context, db Querier) error {
	return c.load(ctx, db, c.query)
}

func queryDigestQuery(include, exclude []string, limit int) string {
	return fmt.Sprintf(`
select ifnull(hg.comment, cast(qd.hostgroup as char)) as hostgroup,
       qd.schemaname,
       qd.digest,
       qd.digest_text,
       sum(qd.count_star) as count_star,
       min(qd.min_time) as min_time,
       max(qd.max_time) as max_time
  from stats.stats_mysql_query_digest qd
  left join runtime_mysql_replication_hostgroups hg
    on (qd.hostgroup = hg.writer_hostgroup or qd.hostgroup = hg.reader_hostgroup)
 where (1=1)%s%s
 group by ifnull(hg.comment, cast(qd.hostgroup as char)), qd.schemaname, qd.digest, qd.digest_text
 order by count_star desc
 limit %d`, likeFilter(include, true), likeFilter(exclude, false), limit)
}

// likeFilter returns the condition for the patterns: "and (a or b)" for
// include patterns and "and (not a and not b)" for exclude patterns, or "" when
// there are no patterns.
func likeFilter(patterns []string, include bool) string {
	if len(patterns) == 0 {
		return ""
	}
	op, sep := "LIKE", " or "
	if !include {
		op, sep = "not LIKE", " and "
	}
	items := make([]string, 0, len(patterns))
	for _, p := range patterns {
		items = append(items, fmt.Sprintf("digest_text %s %s", op, quoteLiteral(p)))
	}
	return "\n   and (" + strings.Join(items, sep) + ")"
}

// quoteLiteral returns p as an SQL string literal. The ProxySQL admin interface
// is SQLite, where a quote is escaped by doubling it and a backslash has no
// special meaning. NUL bytes can't be part of a pattern and are dropped.
func quoteLiteral(p string) string {
	p = strings.ReplaceAll(p, "\x00", "")
	return "'" + strings.ReplaceAll(p, "'", "''") + "'"
}

// ParsePatterns parses a comma-separated list of LIKE patterns, as in
// INCLUDE_QUERY_PATTERN. Every pattern may be wrapped in single quotes, as in
// "'select %', 'commit%'"; the quotes are removed. Empty items are skipped.
func ParsePatterns(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if len(item) >= 2 && item[0] == '\'' && item[len(item)-1] == '\'' {
			item = item[1 : len(item)-1]
		}
		if item == "" {
			continue
		}
		out = append(out, item)
	}
	return out
}
