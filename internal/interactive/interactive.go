// Package interactive shows a command's output full screen, to scroll through and, where it
// lists things to act on, to pick one of them with a cursor.
package interactive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

// None is what Show returns when the user quits without picking an item.
const None = -1

// Page is the text to show and what can be picked in it.
type Page struct {
	// Text is the output, one or more lines, with ANSI colours or without.
	Text string
	// Items are what the cursor moves between, top to bottom. Without any there is no cursor
	// and the keys scroll the text. Lines too long for the screen wrap in a page without
	// items; in one with items they are cut off, and the left and right keys show the rest.
	Items []Item
	// Selected is the index of the item the cursor starts on.
	Selected int
	// Action says what picking an item does, e.g. "check out".
	Action string
}

// Item is something in a page's text the cursor can be on.
type Item struct {
	Line   int // the line of the text it starts on, from 0; this one is highlighted
	Lines  int // how many lines it takes up
	Column int // the screen column its text starts at, where the highlight begins
}

// Supported reports whether a page can be shown: in and out are both a terminal, and one
// that can move its cursor.
func Supported(in io.Reader, out io.Writer) bool {
	return os.Getenv("TERM") != "dumb" && isTerminal(in) && isTerminal(out)
}

func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd())) //nolint:gosec // a file descriptor fits an int
}

// Show shows page on the terminal in and out until the user quits, then puts the screen
// back as it was. It returns the index of the item the user picked, or None.
func Show(ctx context.Context, in io.Reader, out io.Writer, page Page) (int, error) {
	// The caller's ctx ends the program on a signal, so Bubble Tea needn't listen for them.
	return run(newModel(page), tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithoutSignalHandler())
}

func run(m *model, options ...tea.ProgramOption) (int, error) {
	last, err := tea.NewProgram(m, options...).Run()
	if err != nil {
		return None, fmt.Errorf("interactive view: %w (use --no-interactive to print the output)", err)
	}
	end, ok := last.(*model)
	if !ok {
		return None, errors.New("interactive view: it ended in an unknown state")
	}
	return end.picked, nil
}
