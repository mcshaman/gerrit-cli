package interactive

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// style matches the escape sequences that set colours and text styles.
var style = regexp.MustCompile("\x1b\\[[0-9;:]*m")

const (
	reset   = "\x1b[0m"
	reverse = "\x1b[7m"
)

// splitLines splits text into lines that are safe to lay out: tabs become spaces, and of the
// control characters and escape sequences only colours and text styles are left, so text from
// the server can't move the cursor or change the terminal.
func splitLines(text string) []string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = expandTabs(clean(l))
	}
	return lines
}

func clean(line string) string {
	var b strings.Builder
	keep := func(s string) {
		b.WriteString(strings.Map(func(r rune) rune {
			if r != '\t' && (r < ' ' || r >= 0x7f && r < 0xa0) {
				return -1
			}
			return r
		}, stripSequences(s)))
	}
	end := 0
	for _, at := range style.FindAllStringIndex(line, -1) {
		keep(line[end:at[0]])
		b.WriteString(line[at[0]:at[1]])
		end = at[1]
	}
	keep(line[end:])
	return b.String()
}

// stripSequences is ansi.Strip, keeping tabs.
func stripSequences(s string) string {
	parts := strings.Split(s, "\t")
	for i, p := range parts {
		parts[i] = ansi.Strip(p)
	}
	return strings.Join(parts, "\t")
}

const tabWidth = 8

func expandTabs(line string) string {
	parts := strings.Split(line, "\t")
	var b strings.Builder
	column := 0
	for i, p := range parts {
		b.WriteString(p)
		column += ansi.StringWidth(p)
		if i < len(parts)-1 {
			spaces := tabWidth - column%tabWidth
			b.WriteString(strings.Repeat(" ", spaces))
			column += spaces
		}
	}
	return b.String()
}

// wrap breaks line into parts at most width columns wide, each starting with the styles in
// effect where it was broken.
func wrap(line string, width int) []string {
	parts := strings.Split(ansi.Hardwrap(line, width, true), "\n")
	active := ""
	for i, p := range parts {
		parts[i] = active + p
		for _, s := range style.FindAllString(p, -1) {
			if isReset(s) {
				active = ""
			} else {
				active += s
			}
		}
	}
	return parts
}

// highlight shows line in reverse colours from column on.
func highlight(line string, column int) string {
	text := ansi.TruncateLeft(line, column, "")
	text = style.ReplaceAllStringFunc(text, func(s string) string {
		if isReset(s) {
			return s + reverse
		}
		return s
	})
	return ansi.Truncate(line, column, "") + reset + reverse + text + reset
}

func isReset(s string) bool { return s == reset || s == "\x1b[m" }
