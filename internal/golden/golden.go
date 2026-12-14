// Package golden compares test output with files in testdata/. Run the tests with
// -update to rewrite the files after an intended output change, then review the diff.
//
// testdata/<name>.golden is the output for the pinned Gerrit, the oldest one supported.
// Where a newer Gerrit gives different output, testdata/<name>.gerrit-<X.Y>.golden holds
// it for Gerrit X.Y and newer. The tests use those only when GerritVersionEnv names the
// Gerrit the recorded replies came from.
package golden

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// GerritVersionEnv names the environment variable holding the version of the Gerrit that
// testdata/gerrit/ was recorded from, e.g. 3.15.0, when it isn't the pinned one.
const GerritVersionEnv = "GOLDEN_GERRIT_VERSION"

var update = flag.Bool("update", false, "rewrite golden files in testdata/")

// version is a Gerrit release's major and minor version.
type version struct {
	major, minor int
}

func (v version) String() string {
	return fmt.Sprintf("%d.%d", v.major, v.minor)
}

func (v version) atMost(o version) bool {
	return v.major < o.major || v.major == o.major && v.minor <= o.minor
}

var versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)`)

// parseVersion reads the major and minor version from a release such as 3.15.0.
func parseVersion(s string) (version, error) {
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return version{}, fmt.Errorf("gerrit version %q: want a release such as 3.15.0", s)
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return version{}, fmt.Errorf("gerrit version %q: %w", s, err)
	}
	minor, err := strconv.Atoi(m[2])
	if err != nil {
		return version{}, fmt.Errorf("gerrit version %q: %w", s, err)
	}
	return version{major, minor}, nil
}

// goldenPath returns the golden file for name and Gerrit v: the override for the newest
// version up to v, or the pinned version's file when there is none.
func goldenPath(name string, v version) (string, error) {
	base := filepath.Join("testdata", name+".golden")
	prefix := filepath.Join("testdata", name+".gerrit-")
	overrides, err := filepath.Glob(prefix + "*.golden")
	if err != nil {
		return "", fmt.Errorf("find golden files for %s: %w", name, err)
	}
	path := base
	var best version
	for _, o := range overrides {
		ov, err := parseVersion(strings.TrimSuffix(strings.TrimPrefix(o, prefix), ".golden"))
		if err != nil {
			return "", fmt.Errorf("golden file %s: %w", o, err)
		}
		if !ov.atMost(v) || ov.atMost(best) {
			continue
		}
		path = o
		best = ov
	}
	return path, nil
}

// Assert fails the test when got differs from name's golden file.
func Assert(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	gerrit := os.Getenv(GerritVersionEnv)
	if gerrit != "" {
		v, err := parseVersion(gerrit)
		if err != nil {
			t.Fatalf("%s: %v", GerritVersionEnv, err)
		}
		path, err = goldenPath(name, v)
		if err != nil {
			t.Fatal(err)
		}
		if *update {
			updateOverride(t, name, v, path, got)
			return
		}
	}
	if *update {
		write(t, path, got)
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatalf("read golden file (run go test with -update to create it): %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("output differs from %s (run go test with -update if the change is intended)\n"+
			"--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

// updateOverride writes got as name's golden file for Gerrit v when it differs from the
// file v uses now, leaving the pinned version's file alone.
func updateOverride(t *testing.T, name string, v version, current string, got []byte) {
	t.Helper()
	want, err := os.ReadFile(current) //nolint:gosec // test fixture path
	if err == nil && string(want) == string(got) {
		return
	}
	write(t, filepath.Join("testdata", name+".gerrit-"+v.String()+".golden"), got)
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
