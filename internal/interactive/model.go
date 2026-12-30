package interactive

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// row is one line of the screen: a line of the text, or part of one that wraps.
type row struct {
	text string
	line int // the line of the text it is from
}

// model is the state of the view: what it shows, the size of the screen, how far it is
// scrolled and which item the cursor is on.
type model struct {
	page          Page
	lines         []string
	rows          []row
	width, height int // of the text, without the status line; 0 until the size is known
	top, left     int // the first row and column on the screen
	cursor        int // index of the item the cursor is on
	picked        int // index of the item picked, or None
}

func newModel(page Page) *model {
	return &model{page: page, lines: splitLines(page.Text), cursor: page.Selected, picked: None}
}

// Init implements tea.Model.
func (*model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height), nil
	case tea.KeyPressMsg:
		return m.press(msg.String())
	}
	return m, nil
}

// resize fits the text to a new screen size, keeping the line at the top there.
func (m *model) resize(width, height int) *model {
	line := 0
	if m.top < len(m.rows) {
		line = m.rows[m.top].line
	}
	m.width, m.height = max(width, 1), max(height-1, 1)
	m.rows = nil
	for i, l := range m.lines {
		if len(m.page.Items) > 0 {
			m.rows = append(m.rows, row{l, i})
			continue
		}
		for _, part := range wrap(l, m.width) {
			m.rows = append(m.rows, row{part, i})
		}
	}
	for i, r := range m.rows {
		if r.line == line {
			m.top = i
			break
		}
	}
	return m.scrollSideways(0).moveTo(m.cursor).scroll(0)
}

func (m *model) press(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "ctrl+z":
		return m, tea.Suspend
	case "enter":
		if len(m.page.Items) > 0 {
			m.picked = m.cursor
			return m, tea.Quit
		}
		return m.scroll(1), nil
	case "up", "k":
		return m.step(-1), nil
	case "down", "j":
		return m.step(1), nil
	case "pgup", "b":
		return m.move(-m.height), nil
	case "pgdown", "space":
		return m.move(m.height), nil
	case "u":
		return m.move(-max(m.height/2, 1)), nil
	case "d":
		return m.move(max(m.height/2, 1)), nil
	case "home", "g":
		return m.move(-len(m.rows)), nil
	case "end", "G":
		return m.move(len(m.rows)), nil
	case "left":
		return m.scrollSideways(-max(m.width/2, 1)), nil
	case "right":
		return m.scrollSideways(max(m.width/2, 1)), nil
	}
	return m, nil
}

// step moves the cursor to the next (1) or previous (-1) item, or scrolls a row.
func (m *model) step(by int) *model {
	if len(m.page.Items) == 0 {
		return m.scroll(by)
	}
	return m.moveTo(m.cursor + by)
}

// move moves the cursor as many items as fit in rows, at least one, or scrolls that far.
func (m *model) move(rows int) *model {
	items := m.page.Items
	if len(items) == 0 {
		return m.scroll(rows)
	}
	by := 1
	if rows < 0 {
		by = -1
	}
	from, to := items[m.cursor].Line, m.cursor+by
	for next := to + by; next >= 0 && next < len(items) && (items[next].Line-from)*by <= rows*by; next += by {
		to = next
	}
	return m.moveTo(to)
}

// moveTo puts the cursor on an item, or the first or last when there is no such item, and
// scrolls no further than needed to show all of it. At the first and last item, the text
// before and after it shows too.
func (m *model) moveTo(item int) *model {
	items := m.page.Items
	if len(items) == 0 {
		return m
	}
	m.cursor = min(max(item, 0), len(items)-1)
	first, end := items[m.cursor].Line, items[m.cursor].Line+max(items[m.cursor].Lines, 1)
	if m.cursor == len(items)-1 {
		end = len(m.rows)
	}
	m.top = min(max(m.top, end-m.height), first)
	if m.cursor == 0 && end <= m.height {
		m.top = 0
	}
	return m
}

// scroll moves the text by rows, stopping at either end of it.
func (m *model) scroll(rows int) *model {
	m.top = max(min(m.top+rows, len(m.rows)-m.height), 0)
	return m
}

func (m *model) scrollSideways(columns int) *model {
	if len(m.page.Items) == 0 {
		return m
	}
	widest := 0
	for _, l := range m.lines {
		widest = max(widest, ansi.StringWidth(l))
	}
	m.left = max(min(m.left+columns, widest-m.width), 0)
	return m
}

// View implements tea.Model.
func (m *model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if m.height == 0 {
		return v
	}
	var b strings.Builder
	for i := m.top; i < m.top+m.height; i++ {
		if i < len(m.rows) {
			b.WriteString(m.rowText(i) + "\x1b[0m")
		}
		b.WriteString("\n")
	}
	b.WriteString("\x1b[2m" + ansi.Truncate(m.status(), m.width, "") + "\x1b[0m")
	v.SetContent(b.String())
	return v
}

func (m *model) rowText(i int) string {
	text := m.rows[i].text
	if len(m.page.Items) == 0 {
		return text
	}
	if item := m.page.Items[m.cursor]; item.Line == i {
		text = highlight(text, item.Column)
	}
	return ansi.Cut(text, m.left, m.left+m.width)
}

// status is the line at the bottom: where the user is, and the keys.
func (m *model) status() string {
	if n := len(m.page.Items); n > 0 {
		return fmt.Sprintf("%d/%d  ↑/↓ move · enter %s · q quit", m.cursor+1, n, m.page.Action)
	}
	end := min(m.top+m.height, len(m.rows))
	return fmt.Sprintf("%d%%  ↑/↓ scroll · space next page · b previous page · q quit", 100*end/max(len(m.rows), 1))
}
