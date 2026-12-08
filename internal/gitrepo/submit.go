package gitrepo

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Submit actions, as project.config spells them.
const (
	MergeIfNecessary = "merge if necessary"
	FastForwardOnly  = "fast forward only"
)

// allProjects is the project every other one inherits from in the end.
const allProjects = "All-Projects"

// SubmitRules are the project settings that decide whether Gerrit can submit a change.
type SubmitRules struct {
	Action       string // how changes are submitted, e.g. FastForwardOnly
	ContentMerge bool   // whether a file changed on both sides can still merge
	// Assumed lists the settings that couldn't be read, so took Gerrit's defaults.
	Assumed []string
}

// DefaultSubmitRules are Gerrit's defaults: merge if necessary, with content merges.
var DefaultSubmitRules = SubmitRules{Action: MergeIfNecessary, ContentMerge: true}

// ReadSubmitRules reads the project's submit settings from its refs/meta/config, and from
// the projects it inherits from for the settings it leaves to them. remote is the clone's
// remote for project; the parents are fetched from the same server. Settings it can't read
// (often a parent's, which only administrators may see) keep Gerrit's defaults and are
// listed in Assumed, with the reason in err.
func ReadSubmitRules(ctx context.Context, g Git, remote, project string) (SubmitRules, error) {
	rules := DefaultSubmitRules
	var action, content string
	remoteURL, err := g.RemoteURL(ctx, remote)
	if err != nil {
		return assumeAll(rules), err
	}
	source := remote
	seen := map[string]bool{}
	for name := project; name != "" && !seen[name] && (action == "" || content == ""); {
		seen[name] = true
		text, err := g.ProjectConfig(ctx, source)
		if err != nil {
			err = fmt.Errorf("read the submit settings of %s: %w", name, err)
			return assumeUnset(rules, action, content), err
		}
		cfg := parseProjectConfig(text)
		if action == "" {
			action = cfg.action
		}
		if content == "" {
			content = cfg.mergeContent
		}
		parent := cfg.inheritFrom
		if parent == "" && name != allProjects {
			parent = allProjects
		}
		name = parent
		if source, err = ProjectURL(remoteURL, name); err != nil {
			return assumeUnset(rules, action, content), err
		}
	}
	// Read to the top: what nothing sets has Gerrit's defaults, for certain.
	return found(rules, action, content), nil
}

// found fills in the settings that were found.
func found(rules SubmitRules, action, content string) SubmitRules {
	if action != "" {
		rules.Action = action
	}
	if content != "" {
		rules.ContentMerge = content == "true"
	}
	return rules
}

// assumeUnset fills in the settings that were found and lists the others as assumed,
// when reading stopped short.
func assumeUnset(rules SubmitRules, action, content string) SubmitRules {
	rules = found(rules, action, content)
	if action == "" {
		rules.Assumed = append(rules.Assumed, "submit action ("+rules.Action+")")
	}
	if content == "" {
		rules.Assumed = append(rules.Assumed, "content merges (allowed)")
	}
	return rules
}

func assumeAll(rules SubmitRules) SubmitRules {
	return assumeUnset(rules, "", "")
}

// projectConfig is what ReadSubmitRules needs from a project.config; "" means the
// setting is left to the parent project.
type projectConfig struct {
	action       string
	mergeContent string // "true" or "false"
	inheritFrom  string
}

// parseProjectConfig reads the [submit] and [access] settings from a project.config, which
// is in git's config file format.
func parseProjectConfig(text string) projectConfig {
	var cfg projectConfig
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if strings.HasPrefix(line, "[") {
			name, _, _ := strings.Cut(strings.Trim(line, "[]"), " ")
			section = strings.ToLower(name)
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.Trim(strings.TrimSpace(value), `"`)
		switch {
		case section == "submit" && key == "action":
			if v := strings.ToLower(value); v != "inherit" {
				cfg.action = v
			}
		case section == "submit" && key == "mergecontent":
			if v := strings.ToLower(value); v == "true" || v == "false" {
				cfg.mergeContent = v
			}
		case section == "access" && key == "inheritfrom":
			cfg.inheritFrom = value
		}
	}
	return cfg
}

// ProjectURL is the URL of another project on the server raw (a remote URL) points at.
func ProjectURL(raw, project string) (string, error) {
	if project == "" {
		return "", nil
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("parse remote URL %q: %w", raw, err)
		}
		prefix := "/"
		if (u.Scheme == "http" || u.Scheme == "https") && strings.HasPrefix(u.Path, "/a/") {
			prefix = "/a/" // Gerrit's authenticated URL prefix
		}
		u.Path = prefix + project
		return u.String(), nil
	}
	host, _, found := strings.Cut(raw, ":")
	if !found || host == "" {
		return "", errors.New("can't tell the Gerrit server from remote URL " + raw)
	}
	return host + ":" + project, nil
}
