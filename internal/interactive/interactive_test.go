package interactive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// chain is a page of n items of two lines each, on a last line that isn't one.
func chain(n, selected int) Page {
	p := Page{Selected: selected, Action: "check out"}
	for i := range n {
		p.Text += fmt.Sprintf("○ change %d\n│ details %d\n", i, i)
		p.Items = append(p.Items, Item{Line: 2 * i, Lines: 2, Column: 2})
	}
	p.Text += "◆ main\n"
	return p
}

func sized(page Page, width, height int) *model {
	return newModel(page).resize(width, height)
}

var keys = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown}, "home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
	"enter": {Code: tea.KeyEnter}, "space": {Code: tea.KeySpace, Text: " "}, "ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+z": {Code: 'z', Mod: tea.ModCtrl}, "G": {Code: 'g', Mod: tea.ModShift, Text: "G"},
}

// press sends names to m, and returns it with the last key's command.
func press(t *testing.T, m *model, names ...string) (*model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, name := range names {
		key, ok := keys[name]
		if !ok {
			key = tea.KeyPressMsg{Code: rune(name[0]), Text: name}
		}
		_, cmd = m.Update(key)
	}
	return m, cmd
}

func screen(m *model) []string {
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

func TestScrollText(t *testing.T) {
	// Ten lines of text above the status line.
	for _, tt := range []struct {
		keys string
		top  int
	}{
		{"", 0},
		{"up", 0},
		{"down", 1},
		{"j j k", 1},
		{"enter", 1},
		{"space", 10},
		{"pgdown pgdown", 20},
		{"space space space space", 25},
		{"space b", 0},
		{"d", 5},
		{"d d u", 5},
		{"G", 25},
		{"end g", 0},
		{"G home", 0},
		{"right", 0},
		{"x", 0},
	} {
		m, cmd := press(t, sized(Page{Text: numbered(35)}, 40, 11), strings.Fields(tt.keys)...)
		if want := fmt.Sprintf("line %d", tt.top); screen(m)[0] != want || cmd != nil {
			t.Errorf("after %q the top line is %q, want %q", tt.keys, screen(m)[0], want)
		}
		if got := len(screen(m)); got != 11 {
			t.Errorf("after %q the screen has %d lines, want 11", tt.keys, got)
		}
	}
}

func TestMoveCursor(t *testing.T) {
	// Ten lines show five changes.
	for _, tt := range []struct {
		keys        string
		cursor, top int
	}{
		{"", 3, 0},
		{"up", 2, 0},
		{"down", 4, 0},
		{"down down", 5, 2}, // scrolls just far enough for both its lines
		{"k k k k k", 0, 0},
		{"pgdown", 8, 8},
		{"space b", 3, 6},
		{"d", 5, 2},
		{"d u", 3, 2},
		{"G", 19, 31}, // with the branch below the last change
		{"G down", 19, 31},
		{"G pgdown", 19, 31},
		{"end home", 0, 0},
	} {
		m, _ := press(t, sized(chain(20, 3), 40, 11), strings.Fields(tt.keys)...)
		if m.cursor != tt.cursor || m.top != tt.top {
			t.Errorf("after %q the cursor is on %d and the top row %d, want %d and %d",
				tt.keys, m.cursor, m.top, tt.cursor, tt.top)
		}
		if !strings.Contains(m.View().Content, reverse+fmt.Sprintf("change %d", tt.cursor)+reset) {
			t.Errorf("after %q change %d isn't highlighted: %q", tt.keys, tt.cursor, m.View().Content)
		}
	}
}

func TestPageOnAScreenSmallerThanAnItem(t *testing.T) {
	m, _ := press(t, sized(chain(5, 0), 40, 2), "pgdown", "d")
	if m.cursor != 2 || screen(m)[0] != "○ change 2" {
		t.Errorf("the cursor is on %d and the top line %q, want change 2", m.cursor, screen(m)[0])
	}
}

func TestQuitAndPick(t *testing.T) {
	for _, tt := range []struct {
		page   Page
		keys   []string
		picked int
	}{
		{chain(5, 2), []string{"q"}, None},
		{chain(5, 2), []string{"ctrl+c"}, None},
		{chain(5, 2), []string{"enter"}, 2},
		{chain(5, 2), []string{"up", "enter"}, 1},
		{Page{Text: "text"}, []string{"q"}, None},
	} {
		m, cmd := press(t, sized(tt.page, 40, 11), tt.keys...)
		if m.picked != tt.picked || cmd == nil || cmd() != tea.Quit() {
			t.Errorf("after %q picked = %d, want to quit with %d", tt.keys, m.picked, tt.picked)
		}
	}
	if _, cmd := press(t, sized(chain(5, 2), 40, 11), "ctrl+z"); cmd == nil || cmd() != tea.Suspend() {
		t.Error("ctrl+z doesn't suspend")
	}
}

func TestLongLines(t *testing.T) {
	// Text wraps, in its colour on every row.
	m := sized(Page{Text: "\x1b[31mabcdefgh\x1b[0mij\n"}, 4, 5)
	if got := screen(m); got[0] != "abcd" || got[1] != "efgh" || got[2] != "ij" {
		t.Errorf("wrapped = %q", got)
	}
	if !strings.HasPrefix(m.rows[1].text, "\x1b[31mefgh") {
		t.Errorf("second row = %q, want it red", m.rows[1].text)
	}
	// A page with items stays one row a line, and scrolls sideways.
	page := Page{Text: "○ 0123456789\n", Items: []Item{{Column: 2, Lines: 1}}}
	m = sized(page, 6, 3)
	for _, tt := range []struct{ key, want string }{
		{"left", "○ 0123"}, {"right", "123456"}, {"right", "456789"}, {"right", "456789"}, {"left", "123456"},
	} {
		if m, _ = press(t, m, tt.key); screen(m)[0] != tt.want {
			t.Errorf("after %s = %q, want %q", tt.key, screen(m)[0], tt.want)
		}
	}
}

func TestResizeKeepsThePlace(t *testing.T) {
	m, _ := press(t, sized(Page{Text: strings.Repeat("0123456789\n", 9) + numbered(50)}, 40, 11), "space")
	top := screen(m)[0]
	if got := screen(m.resize(5, 8))[0]; got != top[:5] {
		t.Errorf("the top line after a resize = %q, want the start of %q", got, top)
	}
	m, _ = press(t, sized(chain(20, 9), 40, 30), "down")
	if m = m.resize(40, 5); !strings.Contains(strings.Join(screen(m), "\n"), "change 10") {
		t.Errorf("the cursor's change isn't on the smaller screen: %q", screen(m))
	}
}

func TestStatus(t *testing.T) {
	m := sized(chain(5, 2), 80, 11)
	if got := screen(m)[10]; got != "3/5  ↑/↓ move · enter check out · q quit" {
		t.Errorf("status = %q", got)
	}
	m, _ = press(t, sized(Page{Text: numbered(20)}, 80, 11), "G")
	if got := screen(m)[10]; !strings.HasPrefix(got, "100%  ") {
		t.Errorf("status at the end = %q", got)
	}
	if v := newModel(Page{Text: "x"}).View(); !v.AltScreen || v.Content != "" {
		t.Errorf("before the size is known the view is %q", v.Content)
	}
}

func TestSplitLines(t *testing.T) {
	got := splitLines("a\tb\n\x1b[2J\x1b]0;title\x07\x1b[1mbold\x1b[0m\x08\r\n\x1b[31m12\x1b[0m\tc\n")
	want := []string{"a       b", "\x1b[1mbold\x1b[0m", "\x1b[31m12\x1b[0m      c"}
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Errorf("splitLines() = %q, want %q", got, want)
	}
}

func TestHighlight(t *testing.T) {
	// The graph before the text keeps its colours, and the text stays reversed after a style
	// in it ends.
	got := highlight("│ ○ \x1b[1mbold\x1b[0m \x1b[32m✓\x1b[0m", 4)
	want := "│ ○ \x1b[0m\x1b[7m\x1b[1mbold\x1b[0m\x1b[7m \x1b[32m✓\x1b[0m\x1b[7m\x1b[0m"
	if ansi.Strip(got) != "│ ○ bold ✓" || !strings.HasSuffix(got, strings.TrimPrefix(want, "│ ○ ")) {
		t.Errorf("highlight() = %q, want %q", got, want)
	}
}

func TestRun(t *testing.T) {
	var out bytes.Buffer
	options := func(in string) []tea.ProgramOption {
		return []tea.ProgramOption{
			tea.WithInput(strings.NewReader(in)), tea.WithOutput(&out), tea.WithWindowSize(40, 11),
			tea.WithoutSignalHandler(),
		}
	}
	if picked, err := run(newModel(chain(5, 2)), options("j\r")...); err != nil || picked != 3 {
		t.Errorf("run() = %d, %v, want 3", picked, err)
	}
	if picked, err := run(newModel(chain(5, 2)), options("q")...); err != nil || picked != None {
		t.Errorf("run() = %d, %v, want None", picked, err)
	}
	if !strings.Contains(out.String(), "\x1b[?1049h") || !strings.Contains(out.String(), "\x1b[?1049l") {
		t.Error("run() didn't use the alternate screen and leave it")
	}
}

func TestShowStopsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	picked, err := Show(ctx, strings.NewReader(""), &bytes.Buffer{}, chain(5, 2))
	if picked != None || !errors.Is(err, tea.ErrProgramKilled) {
		t.Errorf("Show() with a cancelled context = %d, %v", picked, err)
	}
}

func TestSupported(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	if Supported(null, null) || Supported(strings.NewReader(""), &bytes.Buffer{}) {
		t.Error("Supported() = true for what isn't a terminal")
	}
}
