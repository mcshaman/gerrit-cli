package cli_test

import (
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/cli"

	"github.com/spf13/cobra"
)

// Every command shows examples in --help and its man page, and every flag an example uses
// exists, so examples can't go stale when a flag is renamed.
func TestEveryCommandHasExamples(t *testing.T) {
	root := cli.NewRootCmd(cli.DefaultDeps())
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			walk(sub)
		}
		if cmd.Hidden || cmd.Name() == "help" {
			return
		}
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			if cmd.Example == "" {
				t.Fatal("no Example")
			}
			for line := range strings.Lines(cmd.Example) {
				checkExample(t, root, cmd, strings.TrimRight(line, "\n"))
			}
		})
	}
	walk(root)
}

// checkExample checks one example line: indented, running gerrit, with flags the command has.
func checkExample(t *testing.T, root, cmd *cobra.Command, line string) {
	t.Helper()
	if !strings.HasPrefix(line, "  ") {
		t.Errorf("example %q isn't indented by two spaces", line)
	}
	// Split process substitution, as in source <(gerrit completion zsh), off its words.
	words := shellWords(strings.NewReplacer("<(", "<( ", ")", " )").Replace(line))
	i := 0
	for i < len(words) && words[i] != "gerrit" {
		i++
	}
	if i == len(words) {
		t.Errorf("example %q doesn't run gerrit", line)
		return
	}
	// The gerrit arguments end at a pipe, redirect or comment.
	args := words[i+1:]
	for j, w := range args {
		if w == "|" || w == ">" || w == ")" || strings.HasPrefix(w, "#") {
			args = args[:j]
			break
		}
	}
	ran, _, err := root.Find(args)
	if err != nil {
		t.Errorf("example %q: %v", line, err)
		return
	}
	if !strings.HasPrefix(ran.CommandPath()+" ", cmd.CommandPath()+" ") {
		t.Errorf("example %q runs %q, not %q or one of its subcommands", line, ran.CommandPath(), cmd.CommandPath())
	}
	for _, a := range args {
		if a == "--" {
			break
		}
		// A command taking search operators takes negated ones such as -is:wip too.
		if ran.Annotations["operator-args"] != "" && !strings.HasPrefix(a, "--") && strings.Contains(a, ":") {
			continue
		}
		if !hasFlag(ran, a) {
			t.Errorf("example %q: %s has no flag %s", line, ran.CommandPath(), a)
		}
	}
}

// hasFlag reports whether word, if it is a flag (--name, --name=value or -x), is one of cmd's.
func hasFlag(cmd *cobra.Command, word string) bool {
	if long, ok := strings.CutPrefix(word, "--"); ok {
		name, _, _ := strings.Cut(long, "=")
		return cmd.Flags().Lookup(name) != nil
	}
	if short, ok := strings.CutPrefix(word, "-"); ok && short != "" {
		return cmd.Flags().ShorthandLookup(short[:1]) != nil
	}
	return true
}

// shellWords splits a line into words, keeping quoted strings (without the quotes) whole.
func shellWords(line string) []string {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}
