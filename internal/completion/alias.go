package completion

import (
	"fmt"
	"strings"
)

// ShortName is the second name gerrit is installed under (/usr/bin/grr, a link to gerrit).
const ShortName = "grr"

// AddAlias makes a completion script Cobra generated for name also complete alias, a second
// name for the same program. The scripts call back whatever name was typed, so the alias gets
// the same completions.
func AddAlias(shell, script, name, alias string) (string, error) {
	// Each edit adds alias after the name a line registers completion for.
	var lines []string
	switch shell {
	case "bash":
		lines = []string{"-F __start_" + name + " " + name}
	case "zsh":
		lines = []string{"#compdef " + name, "compdef _" + name + " " + name}
	case "fish":
		wrap := fmt.Sprintf("\n# %s is a short name for %s.\ncomplete -c %s --wraps %s\n", alias, name, alias, name)
		return script + wrap, nil
	default:
		return "", fmt.Errorf("unknown shell %q", shell)
	}
	for _, line := range lines {
		if !strings.Contains(script, line+"\n") {
			return "", fmt.Errorf("add %s to the %s completion script: %q not found", alias, shell, line)
		}
		script = strings.ReplaceAll(script, line+"\n", line+" "+alias+"\n")
	}
	return script, nil
}
