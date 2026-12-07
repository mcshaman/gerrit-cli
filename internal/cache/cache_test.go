package cache_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mcshaman/gerrit-cli/internal/cache"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func TestSaveLoad(t *testing.T) {
	s := cache.Store{Dir: cache.ServerDir(t.TempDir(), "review.example.com", 29418)}
	if err := s.Save("branches/tools/cli", []string{"main", "stable"}, t0); err != nil {
		t.Fatal(err)
	}
	var got []string
	fetched, ok := s.Load("branches/tools/cli", &got)
	if !ok || !fetched.Equal(t0) || strings.Join(got, ",") != "main,stable" {
		t.Fatalf("Load() = %v, %v, %v; want [main stable] fetched at %v", got, fetched, ok, t0)
	}
	if _, ok := s.Load("projects", &got); ok {
		t.Fatal("Load(missing) found an entry")
	}
}

func TestLoadBroken(t *testing.T) {
	s := cache.Store{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(s.Dir, "projects.json"), []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	if _, ok := s.Load("projects", &got); ok {
		t.Fatal("Load(broken) found an entry, want it treated as missing")
	}
}

func TestServerDirAndKeysStayInside(t *testing.T) {
	root := t.TempDir()
	dir := cache.ServerDir(root, "../evil host", 0)
	if filepath.Dir(dir) != root {
		t.Fatalf("ServerDir() = %q, want a direct child of %q", dir, root)
	}
	s := cache.Store{Dir: dir}
	if err := s.Save("branches/../../x", 1, t0); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(path, dir+string(filepath.Separator)) {
			t.Errorf("file %q written outside %q", path, dir)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClaim(t *testing.T) {
	s := cache.Store{Dir: t.TempDir()}
	if !s.Claim("groups", t0, time.Minute) {
		t.Fatal("first Claim() = false")
	}
	if s.Claim("groups", t0.Add(30*time.Second), time.Minute) {
		t.Fatal("Claim() within the window = true")
	}
	if !s.Claim("groups", t0.Add(2*time.Minute), time.Minute) {
		t.Fatal("Claim() after the window = false")
	}
}

func TestClear(t *testing.T) {
	root := filepath.Join(t.TempDir(), "gerrit-cli")
	s := cache.Store{Dir: cache.ServerDir(root, "review", 29418)}
	if err := s.Save("projects", []string{"a"}, t0); err != nil {
		t.Fatal(err)
	}
	if err := cache.Clear(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("cache root still exists: %v", err)
	}
	if err := cache.Clear(root); err != nil {
		t.Fatalf("Clear() of a missing directory = %v", err)
	}
}

func TestDefaultDir(t *testing.T) {
	t.Setenv("GERRIT_CACHE_DIR", "/somewhere/cache")
	if dir, err := cache.DefaultDir(); err != nil || dir != "/somewhere/cache" {
		t.Fatalf("DefaultDir() = %q, %v; want $GERRIT_CACHE_DIR", dir, err)
	}
	t.Setenv("GERRIT_CACHE_DIR", "")
	t.Setenv("XDG_CACHE_HOME", "/xdg")
	if dir, err := cache.DefaultDir(); err != nil || dir != "/xdg/gerrit-cli" {
		t.Fatalf("DefaultDir() = %q, %v; want /xdg/gerrit-cli", dir, err)
	}
}
