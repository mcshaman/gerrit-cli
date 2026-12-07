// Package buildinfo reports which version of the CLI is running.
package buildinfo

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Release builds set these with -ldflags "-X github.com/mcshaman/gerrit-cli/internal/buildinfo.version=…"
// (see .goreleaser.yaml). Other builds fall back to the module and VCS data Go embeds.
var (
	version = ""
	commit  = ""
	date    = ""
)

// Info describes the running binary.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Date    string `json:"date,omitempty"`
}

// Get returns the build information of the running binary.
func Get() Info {
	if version != "" {
		return Info{Version: version, Commit: commit, Date: date}
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return Info{Version: "dev"}
	}
	return fromBuildInfo(bi)
}

func fromBuildInfo(bi *debug.BuildInfo) Info {
	info := Info{Version: "dev"}
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		info.Version = v
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			info.Commit = s.Value
		case "vcs.time":
			info.Date = s.Value
		}
	}
	return info
}

// String formats the information for humans, e.g. "v0.1.0 (commit 1a2b3c4, built 2026-12-07T10:00:00Z)".
func (i Info) String() string {
	var details []string
	if i.Commit != "" {
		details = append(details, "commit "+shortCommit(i.Commit))
	}
	if i.Date != "" {
		details = append(details, "built "+i.Date)
	}
	if len(details) == 0 {
		return i.Version
	}
	return fmt.Sprintf("%s (%s)", i.Version, strings.Join(details, ", "))
}

func shortCommit(c string) string {
	const length = 7
	if len(c) > length {
		return c[:length]
	}
	return c
}
