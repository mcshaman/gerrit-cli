//go:build integration

package itest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/config"
)

// sshConfig returns the dev ssh config gerrit_up.sh wrote, with edit applied, saved in a
// temporary file; GERRIT_SSH_COMMAND then points gerrit at it.
func useSSHConfig(t *testing.T, edit func(string) string) {
	t.Helper()
	settings, _, err := config.Load(os.Getenv("GERRIT_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	path, ok := strings.CutPrefix(settings.SSHCommand, "ssh -F ")
	if !ok {
		t.Fatalf("ssh_command = %q, want ssh -F <file>", settings.SSHCommand)
	}
	data, err := os.ReadFile(path) //nolint:gosec // the dev Gerrit's own ssh config
	if err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(t.TempDir(), "ssh_config")
	if err := os.WriteFile(edited, []byte(edit(string(data))), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GERRIT_SSH_COMMAND", "ssh -F "+edited)
}

// newKey creates an SSH key pair in a temporary directory and returns the private key's path.
func newKey(t *testing.T) string {
	t.Helper()
	key := filepath.Join(t.TempDir(), "id_ed25519")
	cmd := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	return key
}

// replaceLine swaps the ssh config line starting with prefix for line.
func replaceLine(prefix, line string) func(string) string {
	return func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), prefix) {
				l = "  " + line
			}
			out = append(out, l)
		}
		return strings.Join(out, "\n")
	}
}

func chain(edits ...func(string) string) func(string) string {
	return func(s string) string {
		for _, e := range edits {
			s = e(s)
		}
		return s
	}
}

func TestSSHErrors(t *testing.T) {
	sshPort := os.Getenv("GERRIT_SSH_PORT")
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	// A key that isn't the server's, recorded for the server's address.
	wrongKey, err := os.ReadFile(newKey(t) + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(wrongKey))
	if err := os.WriteFile(knownHosts, []byte("[127.0.0.1]:"+sshPort+" "+fields[0]+" "+fields[1]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		edit func(string) string
		env  map[string]string
		want string
	}{
		{
			name: "key not in Gerrit",
			edit: replaceLine("IdentityFile", "IdentityFile "+newKey(t)),
			want: "the server didn't accept your SSH key",
		},
		{
			name: "unknown host key",
			edit: chain(
				replaceLine("StrictHostKeyChecking", "StrictHostKeyChecking yes"),
				replaceLine("UserKnownHostsFile", "UserKnownHostsFile "+filepath.Join(t.TempDir(), "empty")),
			),
			want: "isn't in your known_hosts yet",
		},
		{
			name: "changed host key",
			edit: chain(
				replaceLine("StrictHostKeyChecking", "StrictHostKeyChecking yes"),
				replaceLine("UserKnownHostsFile", "UserKnownHostsFile "+knownHosts),
				replaceLine("HostKeyAlgorithms", ""),
			),
			want: "host key has changed",
		},
		{
			name: "nothing on the port",
			edit: func(s string) string { return s },
			env:  map[string]string{"GERRIT_PORT": "1"},
			want: "nothing accepted the connection on port 1",
		},
		{
			// The dev config's LogLevel ERROR hides this message; ssh's default shows it.
			name: "HTTP port",
			edit: replaceLine("LogLevel", "LogLevel INFO"),
			env:  map[string]string{"GERRIT_PORT": os.Getenv("GERRIT_HTTP_PORT")},
			want: "closed the connection before logging in",
		},
		{
			name: "unknown host",
			edit: func(s string) string { return s },
			env:  map[string]string{"GERRIT_HOST": "no-such-host.invalid"},
			want: `the host "no-such-host.invalid" wasn't found`,
		},
	}

	// With no message at all, gerrit says how to find out more.
	t.Run("silent failure", func(t *testing.T) {
		useSSHConfig(t, func(s string) string { return s })
		t.Setenv("GERRIT_PORT", os.Getenv("GERRIT_HTTP_PORT"))
		if msg := gerritFails(t, "version"); !strings.Contains(msg, " -v -p ") {
			t.Fatalf("error = %q, want a hint to run ssh -v", msg)
		}
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useSSHConfig(t, tt.edit)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			msg := gerritFails(t, "version")
			if !strings.Contains(msg, tt.want) || !strings.Contains(msg, "(ssh said: ") {
				t.Fatalf("error = %q, want it to say %q and show ssh's message", msg, tt.want)
			}
		})
	}
}
