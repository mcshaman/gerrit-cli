package output_test

import (
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/output"
)

func node(text string, children ...*output.GraphNode) *output.GraphNode {
	return &output.GraphNode{Marker: "○", Lines: strings.Split(text, "|"), Children: children}
}

func TestGraph(t *testing.T) {
	// main ← 8 ← 9; on 9: 10 (with 11 on it) and 12 (with 13 and, beside 13, 14).
	root := &output.GraphNode{Marker: "◆", Lines: []string{"main"}, Children: []*output.GraphNode{
		node("Parse|8", node("Validate|9",
			node("Usage|10", node("Print\tit|11")),
			node("Verbose|12", node("Docs|13"), node("Tests|14")),
		)),
	}}
	var b strings.Builder
	if err := output.Graph(&b, root); err != nil {
		t.Fatal(err)
	}
	want := `○ Print it
│ 11
│
○ Usage
│ 10
│
│ ○ Docs
│ │ 13
│ │
│ │ ○ Tests
│ │ │ 14
│ ├─╯
│ ○ Verbose
│ │ 12
├─╯
○ Validate
│ 9
│
○ Parse
│ 8
│
◆ main
`
	if b.String() != want {
		t.Fatalf("Graph() =\n%s\nwant\n%s", b.String(), want)
	}
}

func TestGraphNodeWithoutText(t *testing.T) {
	var b strings.Builder
	if err := output.Graph(&b, &output.GraphNode{Marker: "◆", Children: []*output.GraphNode{node("A")}}); err != nil {
		t.Fatal(err)
	}
	if want := "○ A\n│\n◆\n"; b.String() != want {
		t.Fatalf("Graph() = %q, want %q", b.String(), want)
	}
}
