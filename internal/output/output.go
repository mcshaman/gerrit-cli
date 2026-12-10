// Package output prints command results as aligned tables or as JSON.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

// TimeLayout is how timestamps are shown in tables and detail views.
const TimeLayout = "2006-01-02 15:04"

// Table writes headers and rows as space-aligned columns. Tabs and newlines inside cells are
// replaced by spaces so they can't break the layout.
func Table(w io.Writer, headers []string, rows [][]string) error {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 8, 2, ' ', 0)
	writeRow(tw, headers)
	for _, r := range rows {
		writeRow(tw, r)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	// Padding before an empty last column leaves trailing spaces; drop them.
	var out strings.Builder
	for line := range strings.Lines(buf.String()) {
		out.WriteString(strings.TrimRight(line, " \n") + "\n")
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func writeRow(w io.Writer, cells []string) {
	clean := make([]string, len(cells))
	for i, c := range cells {
		clean[i] = oneLine(c)
	}
	fmt.Fprintf(w, "%s\n", strings.Join(clean, "\t"))
}

// Record is one item in a vertical listing: a title line, then its fields indented below.
type Record struct {
	Title  string
	Fields []Field
}

// Field is a name and value under a record's title, or, with Fields, a name with fields of
// its own indented on the lines below it. A field with neither value nor fields is left out.
type Field struct {
	Name, Value string
	Fields      []Field
}

func (f Field) empty() bool {
	return f.Value == "" && len(f.Fields) == 0
}

// Records writes records one below the other, separated by blank lines, with each record's
// fields indented under its title. Values line up across all records, as do those of fields
// within fields. Values may hold colour (Paint); tabs and newlines in titles and values are
// replaced by spaces.
func Records(w io.Writer, records []Record) error {
	width, subWidth := 0, 0
	for _, r := range records {
		for _, f := range r.Fields {
			width = max(width, len(f.Name))
			for _, sub := range f.Fields {
				subWidth = max(subWidth, len(sub.Name))
			}
		}
	}
	var out strings.Builder
	for i, r := range records {
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(oneLine(r.Title) + "\n")
		for _, f := range r.Fields {
			switch {
			case f.empty():
			case len(f.Fields) > 0:
				fmt.Fprintf(&out, "  %s\n", f.Name)
				for _, sub := range f.Fields {
					if !sub.empty() {
						fmt.Fprintf(&out, "    %-*s  %s\n", subWidth, sub.Name, oneLine(sub.Value))
					}
				}
			default:
				fmt.Fprintf(&out, "  %-*s  %s\n", width, f.Name, oneLine(f.Value))
			}
		}
	}
	_, err := io.WriteString(w, out.String())
	return err
}

var lineBreaks = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

func oneLine(s string) string {
	return lineBreaks.Replace(s)
}

// Color is an ANSI terminal colour.
type Color string

// Colours for Paint.
const (
	Green Color = "32"
	Red   Color = "31"
)

// Paint wraps s in color when on is true, and returns it unchanged otherwise.
func Paint(on bool, color Color, s string) string {
	if !on || s == "" {
		return s
	}
	return "\x1b[" + string(color) + "m" + s + "\x1b[0m"
}

// ColorTerminal reports whether w is a terminal that takes colour: not when NO_COLOR is set
// (https://no-color.org) or TERM is dumb.
func ColorTerminal(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// JSON writes v as indented JSON followed by a newline.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Time formats a Unix timestamp (seconds) in loc; zero prints as an empty string.
func Time(unix int64, loc *time.Location) string {
	if unix == 0 {
		return ""
	}
	return time.Unix(unix, 0).In(loc).Format(TimeLayout)
}
