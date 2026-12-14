package golden

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for in, want := range map[string]version{
		"3.15.0":     {3, 15},
		"3.14":       {3, 14},
		"3.16.0-rc1": {3, 16},
		"4.0.2":      {4, 0},
	} {
		got, err := parseVersion(in)
		if err != nil || got != want {
			t.Errorf("parseVersion(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseVersion("latest"); err == nil {
		t.Error("parseVersion(latest) succeeded, want an error")
	}
}

func TestGoldenPath(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"out.golden", "out.gerrit-3.15.golden", "out.gerrit-3.17.golden", "other.gerrit-3.16.golden"} {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for v, want := range map[version]string{
		{3, 14}: "out.golden",
		{3, 15}: "out.gerrit-3.15.golden",
		{3, 16}: "out.gerrit-3.15.golden",
		{3, 17}: "out.gerrit-3.17.golden",
		{4, 0}:  "out.gerrit-3.17.golden",
	} {
		got, err := goldenPath("out", v)
		if err != nil || got != filepath.Join("testdata", want) {
			t.Errorf("goldenPath(out, %v) = %q, %v; want %q", v, got, err, want)
		}
	}
}

func TestGoldenPathRejectsBadOverride(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("testdata", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("testdata", "out.gerrit-next.golden"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := goldenPath("out", version{3, 15}); err == nil {
		t.Error("goldenPath succeeded with out.gerrit-next.golden, want an error")
	}
}
