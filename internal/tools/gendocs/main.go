// Command gendocs writes the reference for every gerrit command into a directory: Markdown
// (scripts/docs.sh) or, with -man, man pages (the release archives).
//
//	gendocs <dir>
//	gendocs -man -version v0.8.0 -date 1764900000 <dir>
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cli"

	"github.com/spf13/cobra/doc"
)

func main() {
	man := flag.Bool("man", false, "write man pages (section 1) instead of Markdown")
	version := flag.String("version", "", "version shown in the man pages' footer")
	date := flag.Int64("date", 0, "man pages' date, in seconds since 1970 (default: now)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprint(os.Stderr, "usage: gendocs [-man [-version v] [-date seconds]] <output directory>\n")
		os.Exit(2)
	}
	if err := generate(flag.Arg(0), *man, *version, *date); err != nil {
		fmt.Fprintf(os.Stderr, "gendocs: %v\n", err)
		os.Exit(1)
	}
}

func generate(dir string, man bool, version string, date int64) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	ext := "*.md"
	if man {
		ext = "*.1"
	}
	// Remove pages of commands that no longer exist.
	old, err := filepath.Glob(filepath.Join(dir, ext))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	root := cli.NewRootCmd(cli.DefaultDeps())
	if !man {
		return doc.GenMarkdownTree(root, dir)
	}
	when := time.Now()
	if date != 0 {
		when = time.Unix(date, 0)
	}
	source := "gerrit-cli"
	if version != "" {
		source += " " + version
	}
	return doc.GenManTree(root, &doc.GenManHeader{
		Section: "1",
		Date:    &when,
		Source:  source,
		Manual:  "gerrit-cli manual",
	}, dir)
}
