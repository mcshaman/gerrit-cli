// Command gendocs writes the Markdown command reference for every gerrit command into a
// directory (scripts/docs.sh).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mcshaman/gerrit-cli/internal/cli"

	"github.com/spf13/cobra/doc"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprint(os.Stderr, "usage: gendocs <output directory>\n")
		os.Exit(2)
	}
	if err := generate(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "gendocs: %v\n", err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	// Remove pages of commands that no longer exist.
	old, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	return doc.GenMarkdownTree(cli.NewRootCmd(cli.DefaultDeps()), dir)
}
