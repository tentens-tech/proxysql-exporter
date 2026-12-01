package collector

import "context"

const commandCountersQuery = `
select Command,
       Total_Time_us,
       Total_cnt,
       cnt_100us,
       cnt_500us,
       cnt_1ms,
       cnt_5ms,
       cnt_10ms,
       cnt_50ms,
       cnt_100ms,
       cnt_500ms,
       cnt_1s,
       cnt_5s,
       cnt_10s,
       cnt_INFs
  from stats.stats_mysql_commands_counters
 where Total_cnt > 0`

// CommandCounters exposes stats.stats_mysql_commands_counters: the number of
// commands of every type, grouped into execution time buckets.
type CommandCounters struct {
	*table
}

// NewCommandCounters returns the command counters collector.
func NewCommandCounters() *CommandCounters {
	return &CommandCounters{newTable("command_counters",
		[]string{"command"},
		[]metricSpec{
			{"proxysql_command_total_time_us", "The total time spent executing commands of that type, in microseconds"},
			{"proxysql_command_total_cnt", "The total number of commands of that type executed"},
			{"proxysql_command_cnt_100us", "The number of commands of the given type whose execution within 100 microseconds"},
			{"proxysql_command_cnt_500us", "The number of commands of the given type whose execution within 500 microseconds, but exceeded 100 microseconds"},
			{"proxysql_command_cnt_1ms", "The number of commands of the given type whose execution within 1 milliseconds, but exceeded 500 microseconds"},
			{"proxysql_command_cnt_5ms", "The number of commands of the given type whose execution within 5 milliseconds, but exceeded 1 milliseconds"},
			{"proxysql_command_cnt_10ms", "The number of commands of the given type whose execution within 10 milliseconds, but exceeded 5 milliseconds"},
			{"proxysql_command_cnt_50ms", "The number of commands of the given type whose execution within 50 milliseconds, but exceeded 10 milliseconds"},
			{"proxysql_command_cnt_100ms", "The number of commands of the given type whose execution within 100 milliseconds, but exceeded 50 milliseconds"},
			{"proxysql_command_cnt_500ms", "The number of commands of the given type whose execution within 500 milliseconds, but exceeded 100 milliseconds"},
			{"proxysql_command_cnt_1s", "The number of commands of the given type whose execution within 1 second, but exceeded 500 milliseconds"},
			{"proxysql_command_cnt_5s", "The number of commands of the given type whose execution within 5 seconds, but exceeded 1 second"},
			{"proxysql_command_cnt_10s", "The number of commands of the given type whose execution within 10 seconds, but exceeded 5 seconds"},
			{"proxysql_command_cnt_infs", "The number of commands of the given type whose execution exceeded 10 seconds"},
		})}
}

// Update implements Collector.
func (c *CommandCounters) Update(ctx context.Context, db Querier) error {
	return c.load(ctx, db, commandCountersQuery)
}
