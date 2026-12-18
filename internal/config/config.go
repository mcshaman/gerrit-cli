// Package config reads and writes the user's config file
// ($XDG_CONFIG_HOME/gerrit-cli/config.yaml, usually ~/.config/gerrit-cli/config.yaml).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ErrExists is returned by Save when the file exists and overwriting wasn't allowed.
var ErrExists = errors.New("config file already exists")

// Settings are the values a config file can hold. Zero values mean "not set".
type Settings struct {
	Host string `yaml:"host,omitempty"`
	Port int    `yaml:"port,omitempty"`
	User string `yaml:"user,omitempty"`
	// SSHCommand replaces "ssh", e.g. "ssh -F ~/.ssh/gerrit_config".
	SSHCommand string `yaml:"ssh_command,omitempty"`
	// HTTPURL is the server's web address for its REST API, e.g. https://review.example.com/;
	// empty means the root of the server's change URLs.
	HTTPURL string `yaml:"http_url,omitempty"`
	// HTTPUser is the account HTTPToken belongs to; empty means User.
	HTTPUser string `yaml:"http_user,omitempty"`
	// HTTPToken is an HTTP access token for the REST API, from Settings → HTTP Credentials
	// (an HTTP password on older Gerrit). What only the REST API shows, such as submit
	// requirements, needs it.
	HTTPToken string `yaml:"http_token,omitempty"`
	// HTTPTokenCommand prints the HTTP access token, e.g. "secret-tool lookup service
	// gerrit-cli", so the token needn't be stored in this file. HTTPToken wins when both
	// are set.
	HTTPTokenCommand string `yaml:"http_token_command,omitempty"`
	// Pager pages the output of commands that list or show things, e.g. "less -S"; "cat" or
	// "" turns paging off. nil means not set, so $PAGER or less decides.
	Pager *string `yaml:"pager,omitempty"`
}

// DefaultPath returns where the config file lives: $GERRIT_CONFIG when set, otherwise
// gerrit-cli/config.yaml in the user's config directory.
func DefaultPath() (string, error) {
	if p := os.Getenv("GERRIT_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config directory: %w", err)
	}
	return filepath.Join(dir, "gerrit-cli", "config.yaml"), nil
}

// Load reads the config file at path. A missing file is not an error: found is false and
// the settings are empty.
func Load(path string) (s Settings, found bool, err error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path is the user's own config file
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, false, nil
	}
	if err != nil {
		return Settings{}, false, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return Settings{}, true, fmt.Errorf("read config %s: %w", path, err)
	}
	if s.Port < 0 || s.Port > 65535 {
		return Settings{}, true, fmt.Errorf("read config %s: port %d is not a port number", path, s.Port)
	}
	if err := checkPrivate(path, s); err != nil {
		return Settings{}, true, err
	}
	return s, true, nil
}

// checkPrivate refuses a config file holding http_token that other users can read or write,
// as ssh refuses such a private key: the token acts as the user on the server.
func checkPrivate(path string, s Settings) error {
	if s.HTTPToken == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return fmt.Errorf("config file %s holds http_token, but other users can read it (mode %04o): "+
			"run `chmod 600 %s`, or keep the token in a keyring with http_token_command", path, mode, path)
	}
	return nil
}

// Save writes s to path, creating the directory. It refuses to replace an existing file
// unless overwrite is true.
func Save(path string, s Settings, overwrite bool) error {
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%w: %s (use --force to replace it)", ErrExists, path)
		}
	}
	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
