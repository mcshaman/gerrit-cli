package completion_test

import (
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/completion"
)

func TestAddAlias(t *testing.T) {
	tests := []struct {
		shell, script, want string
	}{
		{
			"bash",
			"complete -o default -F __start_gerrit gerrit\nelse\ncomplete -o default -o nospace -F __start_gerrit gerrit\n",
			"complete -o default -F __start_gerrit gerrit grr\nelse\ncomplete -o default -o nospace -F __start_gerrit gerrit grr\n",
		},
		{
			"zsh",
			"#compdef gerrit\ncompdef _gerrit gerrit\n_gerrit() {}\n",
			"#compdef gerrit grr\ncompdef _gerrit gerrit grr\n_gerrit() {}\n",
		},
		{
			"fish",
			"complete -c gerrit -e\n",
			"complete -c gerrit -e\n\n# grr is a short name for gerrit.\ncomplete -c grr --wraps gerrit\n",
		},
	}
	for _, tt := range tests {
		got, err := completion.AddAlias(tt.shell, tt.script, "gerrit", "grr")
		if err != nil || got != tt.want {
			t.Errorf("AddAlias(%s) = %q, %v; want %q", tt.shell, got, err, tt.want)
		}
	}

	// A script that doesn't look like Cobra's fails, rather than quietly skipping the alias.
	if _, err := completion.AddAlias("zsh", "#compdef other\n", "gerrit", "grr"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("AddAlias(unexpected zsh script) error = %v, want one saying what wasn't found", err)
	}
	if _, err := completion.AddAlias("powershell", "", "gerrit", "grr"); err == nil {
		t.Error("AddAlias(powershell) error = nil")
	}
}
