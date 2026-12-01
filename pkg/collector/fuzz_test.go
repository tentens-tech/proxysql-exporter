package collector

import (
	"regexp"
	"strings"
	"testing"
)

// literal matches an SQL string literal
var literal = regexp.MustCompile(`'(?:[^']|'')*'`)

// FuzzQuoteLiteral checks that a pattern can never end the string literal: the
// result is quoted, and every quote inside is doubled.
func FuzzQuoteLiteral(f *testing.F) {
	for _, s := range []string{"select %", "o'brien", "'; drop table t--", "''", "\\'", "\x00'"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, p string) {
		q := quoteLiteral(p)
		if len(q) < 2 || q[0] != '\'' || q[len(q)-1] != '\'' {
			t.Fatalf("not quoted: %q", q)
		}
		inner := q[1 : len(q)-1]
		if strings.Contains(inner, "\x00") {
			t.Fatalf("NUL byte in %q", q)
		}
		if strings.Count(strings.ReplaceAll(inner, "''", ""), "'") != 0 {
			t.Fatalf("lone quote in %q", q)
		}
		if got := strings.ReplaceAll(inner, "''", "'"); got != strings.ReplaceAll(p, "\x00", "") {
			t.Fatalf("literal %q doesn't stand for %q", q, p)
		}
	})
}

// FuzzParsePatterns checks that parsed patterns are never empty and that the
// query built from them keeps its structure.
func FuzzParsePatterns(f *testing.F) {
	for _, s := range []string{"", "'start tran%', 'set names%'", "a,b", "'x'' or 1=1 --'", ",,'',"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		ps := ParsePatterns(s)
		for _, p := range ps {
			if p == "" {
				t.Fatalf("empty pattern from %q", s)
			}
		}
		q := queryDigestQuery(ps, ps, 10)
		// Without the literals only the structure of the query is left
		bare := literal.ReplaceAllString(q, "?")
		if strings.Contains(bare, "'") {
			t.Fatalf("unbalanced quotes:\n%s", q)
		}
		if !strings.HasSuffix(bare, "limit 10") {
			t.Fatalf("query was cut:\n%s", q)
		}
		if n := strings.Count(bare, " LIKE ?"); n != 2*len(ps) {
			t.Fatalf("got %d LIKE conditions, want %d:\n%s", n, 2*len(ps), q)
		}
	})
}
