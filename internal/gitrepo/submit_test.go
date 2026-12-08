package gitrepo_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gitrepo"
	"github.com/mcshaman/gerrit-cli/internal/gitrepo/gittest"
)

const serverURL = "ssh://alice@review.example.com:29418/"

func TestReadSubmitRules(t *testing.T) {
	tests := []struct {
		name    string
		configs map[string]string // by fetch source: "origin", or a parent's URL
		want    gitrepo.SubmitRules
	}{
		{
			name: "set in the project",
			configs: map[string]string{
				"origin": "[submit]\n\taction = fast forward only\n\tmergeContent = false\n",
			},
			want: gitrepo.SubmitRules{Action: gitrepo.FastForwardOnly},
		},
		{
			name: "inherited, through a parent",
			configs: map[string]string{
				"origin":                   "[access]\n\tinheritFrom = Parent\n[submit]\n\taction = inherit\n",
				serverURL + "Parent":       "# comment\n[submit]\n\tmergeContent = false\n",
				serverURL + "All-Projects": "[submit]\n\tmergeContent = true\n\taction = \"rebase if necessary\"\n",
			},
			want: gitrepo.SubmitRules{Action: "rebase if necessary"},
		},
		{
			name: "nothing set anywhere",
			configs: map[string]string{
				"origin":                   "[project]\n\tdescription = x\n",
				serverURL + "All-Projects": "[capability]\n",
			},
			want: gitrepo.DefaultSubmitRules,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gittest.New()
			g.Remotes["origin"] = serverURL + "demo"
			g.Configs = tt.configs
			got, err := gitrepo.ReadSubmitRules(t.Context(), g, "origin", "demo")
			if err != nil || got.Action != tt.want.Action || got.ContentMerge != tt.want.ContentMerge || len(got.Assumed) != 0 {
				t.Fatalf("ReadSubmitRules() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestReadSubmitRulesUnreadable(t *testing.T) {
	// The project sets the action, but All-Projects, which would say about content
	// merges, is for administrators only.
	g := gittest.New()
	g.Remotes["origin"] = serverURL + "demo"
	g.Configs["origin"] = "[submit]\n\taction = fast forward only\n"
	got, err := gitrepo.ReadSubmitRules(t.Context(), g, "origin", "demo")
	if err == nil || !strings.Contains(err.Error(), "read the submit settings of All-Projects") {
		t.Fatalf("ReadSubmitRules() error = %v, want All-Projects unreadable", err)
	}
	if got.Action != gitrepo.FastForwardOnly || !got.ContentMerge || !slices.Equal(got.Assumed, []string{"content merges (allowed)"}) {
		t.Fatalf("ReadSubmitRules() = %+v, want the project's action and the default for content merges", got)
	}

	// Not even the remote.
	got, err = gitrepo.ReadSubmitRules(t.Context(), gittest.New(), "origin", "demo")
	if err == nil || len(got.Assumed) != 2 {
		t.Fatalf("ReadSubmitRules() without a remote = %+v, %v; want everything assumed", got, err)
	}
}

func TestProjectURL(t *testing.T) {
	tests := map[string]string{
		"ssh://alice@review.example.com:29418/demo.git": "ssh://alice@review.example.com:29418/All-Projects",
		"https://review.example.com/a/demo":             "https://review.example.com/a/All-Projects",
		"https://review.example.com/demo":               "https://review.example.com/All-Projects",
		"review.example.com:demo":                       "review.example.com:All-Projects",
	}
	for raw, want := range tests {
		if got, err := gitrepo.ProjectURL(raw, "All-Projects"); err != nil || got != want {
			t.Errorf("ProjectURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := gitrepo.ProjectURL("/srv/demo", "All-Projects"); err == nil {
		t.Error("ProjectURL(/srv/demo) error = nil")
	}
}
