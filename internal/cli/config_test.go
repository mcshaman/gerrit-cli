package cli_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestConfigInitFromFlags(t *testing.T) {
	e := newEnv(t)
	res := e.mustRun(t, "", "config", "init", "--host", "review.example.com", "--port", "2222", "--user", "alice")
	if !strings.Contains(res.stdout, "Saved "+e.configPath) {
		t.Fatalf("config init output = %q, want the saved path", res.stdout)
	}
	got, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "host: review.example.com\nport: 2222\nuser: alice\n"; string(got) != want {
		t.Fatalf("config file = %q, want %q", got, want)
	}
	// The completion cache starts filling from the new file straight away.
	if want := [][]string{{"cache", "refresh"}}; !slices.EqualFunc(e.refreshes, want, slices.Equal) {
		t.Fatalf("background refreshes = %q, want %q", e.refreshes, want)
	}
	if !strings.Contains(res.stdout, "in the background") {
		t.Fatalf("config init output = %q, want it to say the cache is filling", res.stdout)
	}
}

func TestConfigInitPromptsForHost(t *testing.T) {
	e := newEnv(t)
	e.stdin = "  review.example.com \n"
	res := e.mustRun(t, "", "config", "init")
	if !strings.Contains(res.stderr, "Gerrit SSH host") {
		t.Fatalf("config init stderr = %q, want a prompt", res.stderr)
	}
	got, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "host: review.example.com\n"; string(got) != want {
		t.Fatalf("config file = %q, want %q", got, want)
	}
}

func TestConfigInitErrors(t *testing.T) {
	e := newEnv(t)
	if res := e.run(t, "config", "init"); res.err == nil || !strings.Contains(res.err.Error(), "--host") {
		t.Fatalf("config init with no answer: error = %v, want one about --host", res.err)
	}

	e.writeConfig(t, "host: old\n")
	if res := e.run(t, "config", "init", "--host", "new"); res.err == nil || !strings.Contains(res.err.Error(), "--force") {
		t.Fatalf("config init over a file: error = %v, want one about --force", res.err)
	}
	if len(e.refreshes) != 0 {
		t.Fatalf("background refreshes after a failed init = %q, want none", e.refreshes)
	}
	e.mustRun(t, "", "config", "init", "--host", "new", "--force")
}

func TestConfigInitReplacesBrokenFile(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "hots: typo\n")
	e.mustRun(t, "", "config", "init", "--host", "new", "--force")
}

func TestConfigShow(t *testing.T) {
	e := newEnv(t)
	e.configPath = "/home/alice/.config/gerrit-cli/config.yaml"
	e.mustRun(t, "config_show_empty", "config", "show")
}

func TestConfigShowSources(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "host: review.example.com\nport: 2222\n")
	t.Setenv("GERRIT_USER", "alice")
	t.Setenv("GERRIT_SSH_COMMAND", "ssh -F /tmp/gerrit_config")
	res := e.mustRun(t, "", "config", "show", "--port", "29418")
	got := strings.Join(strings.Fields(res.stdout), " ") // ignore column widths
	for _, want := range []string{
		"host review.example.com config file",
		"port 29418 flag --port",
		"user alice env GERRIT_USER",
		"ssh_command ssh -F /tmp/gerrit_config env GERRIT_SSH_COMMAND",
		"Config file: " + e.configPath,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config show output = %q, want it to contain %q", res.stdout, want)
		}
	}
}

func TestConfigShowJSON(t *testing.T) {
	e := newEnv(t)
	e.configPath = "/home/alice/.config/gerrit-cli/config.yaml"
	e.mustRun(t, "config_show_json", "config", "show", "--json", "--host", "review.example.com", "--port", "0")
}

func TestConfigShowHTTPSettings(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "http_url: https://web.example.com/\nhttp_user: alice\nhttp_token: from-the-file\n")
	t.Setenv("GERRIT_HTTP_TOKEN", "from-the-env")
	res := e.mustRun(t, "", "config", "show")
	got := strings.Join(strings.Fields(res.stdout), " ")
	for _, want := range []string{
		"http_url https://web.example.com/ config file",
		"http_user alice config file",
		"http_token (set) env GERRIT_HTTP_TOKEN",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config show = %q, want it to contain %q", res.stdout, want)
		}
	}
	res = e.mustRun(t, "", "config", "show", "--json")
	if !strings.Contains(res.stdout, `"httpTokenSet": true`) || !strings.Contains(res.stdout, `"httpTokenCommand": ""`) {
		t.Errorf("config show --json = %q, want httpTokenSet true", res.stdout)
	}
	for _, out := range []string{got, res.stdout} {
		if strings.Contains(out, "from-the") {
			t.Fatalf("config show printed the token: %q", out)
		}
	}
}

func TestConfigShowTokenCommand(t *testing.T) {
	e := newEnv(t)
	t.Setenv("GERRIT_HTTP_TOKEN_COMMAND", "secret-tool lookup service gerrit-cli")
	res := e.mustRun(t, "", "config", "show")
	got := strings.Join(strings.Fields(res.stdout), " ")
	for _, want := range []string{
		"http_token (from http_token_command) not set",
		"http_token_command secret-tool lookup service gerrit-cli env GERRIT_HTTP_TOKEN_COMMAND",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config show = %q, want it to contain %q", res.stdout, want)
		}
	}
	if len(e.tokenRuns) != 0 {
		t.Errorf("config show ran %q, want no token command", e.tokenRuns)
	}
}
