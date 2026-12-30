package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/config"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	want := config.Settings{Host: "review.example.com", Port: 2222, User: "alice"}

	if err := config.Save(path, want, false); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, found, err := config.Load(path)
	if err != nil || !found {
		t.Fatalf("Load() = _, %v, %v; want found, nil", found, err)
	}
	if got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file mode = %o, want 600", perm)
	}
}

func TestSaveRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.Save(path, config.Settings{Host: "a"}, false); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, config.Settings{Host: "b"}, false); !errors.Is(err, config.ErrExists) {
		t.Fatalf("Save() error = %v, want ErrExists", err)
	}
	if err := config.Save(path, config.Settings{Host: "b"}, true); err != nil {
		t.Fatalf("Save(overwrite) error = %v", err)
	}
	if got, _, _ := config.Load(path); got.Host != "b" {
		t.Fatalf("host after overwrite = %q, want b", got.Host)
	}
}

func TestLoadMissingFile(t *testing.T) {
	got, found, err := config.Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil || found || got != (config.Settings{}) {
		t.Fatalf("Load(missing) = %+v, %v, %v; want empty, false, nil", got, found, err)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := map[string]string{
		"unknown key": "hostname: review\n",
		"bad port":    "port: 70000\n",
		"not yaml":    "host: [\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := config.Load(path); err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
		})
	}
}

func TestLoadEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, found, err := config.Load(path); err != nil || !found || got != (config.Settings{}) {
		t.Fatalf("Load(empty) = %+v, %v, %v", got, found, err)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("GERRIT_CONFIG", "/tmp/custom.yaml")
	if got, err := config.DefaultPath(); err != nil || got != "/tmp/custom.yaml" {
		t.Fatalf("DefaultPath() = %q, %v; want the GERRIT_CONFIG value", got, err)
	}

	t.Setenv("GERRIT_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "/home/alice/.config")
	got, err := config.DefaultPath()
	if err != nil || !strings.HasSuffix(got, filepath.Join("gerrit-cli", "config.yaml")) {
		t.Fatalf("DefaultPath() = %q, %v", got, err)
	}
}

func TestLoadRefusesReadableToken(t *testing.T) {
	tests := []struct {
		content string
		mode    os.FileMode
		wantErr bool
	}{
		{"http_token: t0ken\n", 0o600, false},
		{"http_token: t0ken\n", 0o400, false},
		{"http_token: t0ken\n", 0o644, true},
		{"http_token: t0ken\n", 0o620, true},
		// Nothing secret: any mode will do.
		{"host: review.example.com\n", 0o644, false},
		{"http_token_command: pass show gerrit-cli\n", 0o644, false},
	}
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, tt.mode); err != nil {
			t.Fatal(err)
		}
		_, _, err := config.Load(path)
		if tt.wantErr != (err != nil) {
			t.Errorf("Load(%q, %04o) error = %v, want error %v", tt.content, tt.mode, err, tt.wantErr)
		}
		if err != nil && (!strings.Contains(err.Error(), "chmod 600 "+path) || strings.Contains(err.Error(), "t0ken")) {
			t.Errorf("Load(%04o) error = %q, want the chmod fix and no token", tt.mode, err)
		}
	}
}

func TestLoadInteractive(t *testing.T) {
	for content, want := range map[string]*bool{
		"host: review\n":       nil,
		"interactive: true\n":  new(true),
		"interactive: false\n": new(false),
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got, _, err := config.Load(path)
		if err != nil {
			t.Fatalf("Load(%q) error = %v", content, err)
		}
		if (got.Interactive == nil) != (want == nil) || got.Interactive != nil && *got.Interactive != *want {
			t.Errorf("Load(%q).Interactive = %v, want %v", content, got.Interactive, want)
		}
	}
}
