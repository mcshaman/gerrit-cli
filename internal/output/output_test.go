package output_test

import (
	"bytes"
	"os"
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

func TestRecords(t *testing.T) {
	var buf bytes.Buffer
	err := output.Records(&buf, []output.Record{
		{Title: "1  Add a\tthing", Fields: []output.Field{
			{Name: "status", Value: "Ready"}, {Name: "votes"}, {Name: "owner", Value: "Alice\nExample"},
		}},
		{Title: "2  Fix it", Fields: []output.Field{
			{Name: "status", Value: "WIP"},
			{Name: "votes", Fields: []output.Field{{Name: "Code-Review", Value: "+2 +1"}, {Name: "Verified", Value: "-1"}, {Name: "Empty"}}},
			{Name: "none", Fields: []output.Field{}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "1  Add a thing\n" +
		"  status  Ready\n" +
		"  owner   Alice Example\n" +
		"\n" +
		"2  Fix it\n" +
		"  status  WIP\n" +
		"  votes\n" +
		"    Code-Review  +2 +1\n" +
		"    Verified     -1\n"
	if got := buf.String(); got != want {
		t.Fatalf("Records() =\n%s\nwant\n%s", got, want)
	}
}

func TestPaint(t *testing.T) {
	if got := output.Paint(true, output.Green, "+2"); got != "\x1b[32m+2\x1b[0m" {
		t.Errorf("Paint(on) = %q", got)
	}
	if got := output.Paint(false, output.Red, "-1"); got != "-1" {
		t.Errorf("Paint(off) = %q, want it unchanged", got)
	}
	if got := output.Paint(true, output.Red, ""); got != "" {
		t.Errorf("Paint(empty) = %q, want empty", got)
	}
}

func TestColorTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	if output.ColorTerminal(&bytes.Buffer{}) {
		t.Error("ColorTerminal(buffer) = true, want false")
	}
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if output.ColorTerminal(f) {
		t.Error("ColorTerminal(regular file) = true, want false")
	}
	t.Setenv("NO_COLOR", "1")
	if output.ColorTerminal(os.Stdout) {
		t.Error("ColorTerminal with NO_COLOR = true, want false")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if output.ColorTerminal(os.Stdout) {
		t.Error("ColorTerminal with TERM=dumb = true, want false")
	}
}
