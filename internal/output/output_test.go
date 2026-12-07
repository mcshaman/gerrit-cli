package output_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/output"
)

func TestTable(t *testing.T) {
	var buf bytes.Buffer
	err := output.Table(&buf, []string{"NAME", "STATE"}, [][]string{
		{"a-long-project-name", "ACTIVE"},
		{"tab\tand\nnewline", "READ_ONLY"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "NAME                 STATE\n" +
		"a-long-project-name  ACTIVE\n" +
		"tab and newline      READ_ONLY\n"
	if got := buf.String(); got != want {
		t.Fatalf("Table() =\n%s\nwant\n%s", got, want)
	}
}

func TestJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := output.JSON(&buf, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "{\n  \"a\": 1\n}\n"; got != want {
		t.Fatalf("JSON() = %q, want %q", got, want)
	}
}

func TestTime(t *testing.T) {
	if got := output.Time(0, time.UTC); got != "" {
		t.Fatalf("Time(0) = %q, want empty", got)
	}
	if got, want := output.Time(1765000000, time.UTC), "2025-12-06 05:46"; got != want {
		t.Fatalf("Time() = %q, want %q", got, want)
	}
}
