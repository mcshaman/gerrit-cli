package output

import (
	"io"
	"strings"
)

// GraphNode is a node in a Graph: a marker, the lines of text beside it, and the nodes built
// on it.
type GraphNode struct {
	Marker string
	Lines  []string
	// Children are drawn above the node. The first stays in the node's column; each of the
	// others branches off to the right of it, below the first, in order.
	Children []*GraphNode
}

// GraphLine is one line of a drawn graph.
type GraphLine struct {
	Text string
	// Node is the node whose first line this is, nil on every other line, and Column the
	// screen column its text starts at.
	Node   *GraphNode
	Column int
}

// Graph writes the graph GraphLines draws.
func Graph(w io.Writer, root *GraphNode) error {
	var b strings.Builder
	for _, l := range GraphLines(root) {
		b.WriteString(l.Text + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// GraphLines draws root and the nodes built on it newest first, as git log --graph does: a
// line of nodes stays in one column, and only where a node has more than one child does a
// column open to its right. A line with only the columns on it separates one node from the
// next, except where a column closing already does.
//
//	○ Print the usage
//	│
//	│ ○ Add a --verbose flag
//	├─╯
//	○ Validate the flags
func GraphLines(root *GraphNode) []GraphLine {
	return drawNode(nil, root, 0, true)
}

func drawNode(lines []GraphLine, n *GraphNode, col int, isRoot bool) []GraphLine {
	lanes := strings.Repeat("│ ", col)
	for i, child := range n.Children {
		if i == 0 {
			lines = drawNode(lines, child, col, false)
			lines = append(lines, GraphLine{Text: lanes + "│"})
			continue
		}
		lines = drawNode(lines, child, col+1, false)
		lines = append(lines, GraphLine{Text: lanes + "├─╯"})
	}
	first := GraphLine{Text: lanes + n.Marker, Node: n, Column: 2*col + 2}
	if len(n.Lines) == 0 {
		return append(lines, first)
	}
	first.Text = trimLine(first.Text + " " + oneLine(n.Lines[0]))
	lines = append(lines, first)
	below := "│ "
	if isRoot {
		below = "  "
	}
	for _, line := range n.Lines[1:] {
		lines = append(lines, GraphLine{Text: trimLine(lanes + below + oneLine(line))})
	}
	return lines
}

func trimLine(s string) string { return strings.TrimRight(s, " ") }
