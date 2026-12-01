package collector

import (
	"reflect"
	"strings"
	"testing"
)

func TestParsePatterns(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{" , ,", nil},
		{"''", nil},
		{"'start tran%', 'set names%', 'commit%', 'select %table_name'",
			[]string{"start tran%", "set names%", "commit%", "select %table_name"}},
		{"select%,  'insert%'  ", []string{"select%", "insert%"}},
		{"'", []string{"'"}},
		{"'it''s%'", []string{"it''s%"}},
	}
	for _, tt := range tests {
		if got := ParsePatterns(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParsePatterns(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestQuoteLiteral(t *testing.T) {
	tests := map[string]string{
		"select %":          `'select %'`,
		"o'brien":           `'o''brien'`,
		"x' or '1'='1":      `'x'' or ''1''=''1'`,
		`back\slash`:        `'back\slash'`,
		"nul\x00byte":       `'nulbyte'`,
		"'; drop table t--": `'''; drop table t--'`,
	}
	for in, want := range tests {
		if got := quoteLiteral(in); got != want {
			t.Errorf("quoteLiteral(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestQueryDigestQuery(t *testing.T) {
	q := queryDigestQuery(nil, nil, 10)
	if strings.Contains(q, "LIKE") {
		t.Errorf("no patterns, but a LIKE filter:\n%s", q)
	}
	if !strings.HasSuffix(q, "limit 10") {
		t.Errorf("no limit:\n%s", q)
	}

	q = queryDigestQuery([]string{"select%", "insert%"}, []string{"commit%", "x'y"}, 3)
	for _, want := range []string{
		"and (digest_text LIKE 'select%' or digest_text LIKE 'insert%')",
		"and (digest_text not LIKE 'commit%' and digest_text not LIKE 'x''y')",
		"limit 3",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("query lacks %q:\n%s", want, q)
		}
	}

	if c := NewQueryDigest(nil, nil, -1); !strings.HasSuffix(c.query, "limit 10") {
		t.Errorf("a non-positive limit must use the default:\n%s", c.query)
	}
}
