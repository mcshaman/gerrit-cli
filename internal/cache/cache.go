// Package cache keeps completion data on disk, one directory per Gerrit server, so tab
// completion can answer without contacting the server.
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultDir is $GERRIT_CACHE_DIR if set, else gerrit-cli in the user's cache directory
// (~/.cache/gerrit-cli).
func DefaultDir() (string, error) {
	if dir := os.Getenv("GERRIT_CACHE_DIR"); dir != "" {
		return dir, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the cache directory: %w", err)
	}
	return filepath.Join(dir, "gerrit-cli"), nil
}

// Store reads and writes cache entries for one server.
type Store struct {
	Dir string // the server's directory, see ServerDir
}

// ServerDir is the directory for a server inside the cache root, e.g. review.example.com_29418.
func ServerDir(root, host string, port int) string {
	return filepath.Join(root, safeName(host)+"_"+strconv.Itoa(port))
}

type entry struct {
	Fetched time.Time       `json:"fetched"`
	Data    json.RawMessage `json:"data"`
}

// Load reads the entry key into v and returns when it was fetched. found is false when
// there is no entry or it can't be read (a broken entry is treated as missing).
func (s Store) Load(key string, v any) (fetched time.Time, found bool) {
	raw, err := os.ReadFile(s.path(key))
	if err != nil {
		return time.Time{}, false
	}
	var e entry
	if json.Unmarshal(raw, &e) != nil || json.Unmarshal(e.Data, v) != nil {
		return time.Time{}, false
	}
	return e.Fetched, true
}

// Save writes v as the entry key, fetched at the given time. The file is replaced
// atomically, so a reader never sees half an entry.
func (s Store) Save(key string, v any, fetched time.Time) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	raw, err := json.Marshal(entry{Fetched: fetched, Data: data})
	if err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	path := s.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("save cache %s: %w", key, err)
	}
	return nil
}

// Claim records that a refresh of key is starting and reports whether the caller should
// run it: false when another refresh was claimed within the last window.
func (s Store) Claim(key string, now time.Time, window time.Duration) bool {
	path := s.path(key) + ".refreshing"
	if info, err := os.Stat(path); err == nil && now.Sub(info.ModTime()) < window {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return false
	}
	return os.Chtimes(path, now, now) == nil
}

// Clear removes every cache entry under root, for all servers.
func Clear(root string) error {
	if err := os.RemoveAll(root); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear cache: %w", err)
	}
	return nil
}

func (s Store) path(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = safeName(p)
	}
	return filepath.Join(s.Dir, filepath.Join(parts...)+".json")
}

// safeName turns s into one file name: characters other than letters, digits, '.', '-' and
// '_' become %XX, so different names never collide and nothing escapes the directory.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == '.' && b.Len() > 0:
			b.WriteRune(r)
		default:
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
	}
	if b.Len() == 0 {
		return "%"
	}
	return b.String()
}
