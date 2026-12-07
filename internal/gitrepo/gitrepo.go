// Package gitrepo works with the git repository the user is in: which Gerrit project and
// branch it is, and the git commands that push to and fetch from Gerrit.
package gitrepo

import (
	"net/url"
	"strconv"
	"strings"
)

// Remote is a parsed git remote URL.
type Remote struct {
	Scheme  string // ssh, http, https, or "scp" for user@host:path
	Host    string
	Port    int // 0 when the URL doesn't say
	Project string
}

// ParseRemoteURL understands ssh://, http(s):// and scp-like (user@host:path) remotes.
// ok is false for anything else, such as local paths.
func ParseRemoteURL(raw string) (r Remote, ok bool) {
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return Remote{}, false
		}
		r = Remote{Scheme: u.Scheme, Host: u.Hostname()}
		if p := u.Port(); p != "" {
			r.Port, _ = strconv.Atoi(p)
		}
		path := strings.Trim(u.Path, "/")
		if r.Scheme == "http" || r.Scheme == "https" {
			path = strings.TrimPrefix(path, "a/") // Gerrit's authenticated URL prefix
		}
		r.Project = strings.TrimSuffix(path, ".git")
		if r.Project == "" {
			return Remote{}, false
		}
		return r, true
	}

	// scp-like: [user@]host:path, but not a local path such as /srv/repo or C:\repo.
	hostPart, path, found := strings.Cut(raw, ":")
	if !found || hostPart == "" || strings.ContainsAny(hostPart, `/\`) {
		return Remote{}, false
	}
	if i := strings.LastIndex(hostPart, "@"); i >= 0 {
		hostPart = hostPart[i+1:]
	}
	r = Remote{Scheme: "scp", Host: hostPart, Project: strings.TrimSuffix(strings.Trim(path, "/"), ".git")}
	if r.Host == "" || r.Project == "" {
		return Remote{}, false
	}
	return r, true
}

// Matches reports whether the remote points at the Gerrit server reached as host:port.
// Hosts may be ~/.ssh/config aliases, so an ssh remote on the same non-zero port also counts.
func (r Remote) Matches(host string, port int) bool {
	if strings.EqualFold(r.Host, host) {
		return true
	}
	return r.Scheme == "ssh" && port != 0 && r.Port == port
}
