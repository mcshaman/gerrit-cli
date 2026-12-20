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

// Graph draws root and the nodes built on it newest first, as git log --graph does: a line
// of nodes stays in one column, and only where a node has more than one child does a column
// open to its right.
//
//	○ Print the usage
//	│ ○ Add a --verbose flag
//	├─╯
//	○ Validate the flags
func Graph(w io.Writer, root *GraphNode) error {
	var b strings.Builder
	drawNode(&b, root, 0, true)
	_, err := io.WriteString(w, b.String())
	return err
}

func drawNode(b *strings.Builder, n *GraphNode, col int, isRoot bool) {
	lanes := strings.Repeat("│ ", col)
	for i, child := range n.Children {
		if i == 0 {
			drawNode(b, child, col, false)
			continue
		}
		drawNode(b, child, col+1, false)
		writeLine(b, lanes+"├─╯")
	}
	below := "│ "
	if isRoot {
		below = "  "
	}
	for i, line := range n.Lines {
		if i == 0 {
			writeLine(b, lanes+n.Marker+" "+oneLine(line))
		} else {
			writeLine(b, lanes+below+oneLine(line))
		}
	}
	if len(n.Lines) == 0 {
		writeLine(b, lanes+n.Marker)
	}
}

func writeLine(b *strings.Builder, s string) {
	b.WriteString(strings.TrimRight(s, " ") + "\n")
}
