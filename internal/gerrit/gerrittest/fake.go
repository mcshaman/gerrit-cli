// Package gerrittest provides a scripted gerrit.Client for tests.
package gerrittest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Fake is a gerrit.Client and gerrit.REST that answers only the commands and REST paths it
// was told about and records every call. An unexpected command returns an error, so a test fails loudly when a
// command runs something it shouldn't (for example a write command).
type Fake struct {
	mu       sync.Mutex
	replies  map[string]reply
	branches map[string][]string
	rest     map[string]reply
	posts    map[string]reply
	calls    [][]string
}

type reply struct {
	out []byte
	err error
}

// New returns a Fake with no scripted replies.
func New() *Fake {
	return &Fake{
		replies:  map[string]reply{},
		branches: map[string][]string{},
		rest:     map[string]reply{},
		posts:    map[string]reply{},
	}
}

// Reply makes the command args answer with out.
func (f *Fake) Reply(out string, args ...string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[key(args)] = reply{out: []byte(out)}
	return f
}

// Fail makes the command args return err.
func (f *Fake) Fail(err error, args ...string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[key(args)] = reply{err: err}
	return f
}

// Run implements gerrit.Client.
func (f *Fake) Run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, slices.Clone(args))
	r, ok := f.replies[key(args)]
	if !ok {
		return nil, fmt.Errorf("gerrittest: unexpected command %q", args)
	}
	return r.out, r.err
}

// ReplyBranches makes Branches(project) return names.
func (f *Fake) ReplyBranches(project string, names ...string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.branches[project] = names
	return f
}

// Branches implements gerrit.Client. It is recorded in Calls as "branches <project>".
func (f *Fake) Branches(_ context.Context, project string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, []string{"branches", project})
	names, ok := f.branches[project]
	if !ok {
		return nil, fmt.Errorf("gerrittest: unexpected branch listing for %q", project)
	}
	return slices.Clone(names), nil
}

// CommandLine implements gerrit.Client. It isn't recorded in Calls, since nothing runs.
func (*Fake) CommandLine(args ...string) string {
	words := []string{"ssh", "review.example.com", "gerrit"}
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " '\"") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

// ReplyREST makes Get(path) return body.
func (f *Fake) ReplyREST(body, path string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rest[path] = reply{out: []byte(body)}
	return f
}

// FailREST makes Get(path) return err.
func (f *Fake) FailREST(err error, path string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rest[path] = reply{err: err}
	return f
}

// Get implements gerrit.REST. It is recorded in Calls as "GET <path>".
func (f *Fake) Get(_ context.Context, path string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, []string{"GET", path})
	r, ok := f.rest[path]
	if !ok {
		return nil, fmt.Errorf("gerrittest: unexpected REST request %q", path)
	}
	return r.out, r.err
}

// ReplyPost makes Post(path) return body.
func (f *Fake) ReplyPost(body, path string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts[path] = reply{out: []byte(body)}
	return f
}

// FailPost makes Post(path) return err.
func (f *Fake) FailPost(err error, path string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts[path] = reply{err: err}
	return f
}

// Post implements gerrit.REST. It is recorded in Calls as "POST <path>".
func (f *Fake) Post(_ context.Context, path string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, []string{"POST", path})
	r, ok := f.posts[path]
	if !ok {
		return nil, fmt.Errorf("gerrittest: unexpected REST write %q", path)
	}
	return r.out, r.err
}

// PostCommand implements gerrit.REST. It isn't recorded in Calls, since nothing runs.
func (*Fake) PostCommand(path string) (string, error) {
	return "curl --request POST --user alice https://review.example.com/a/" + path, nil
}

// Calls returns every command run so far, in order.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func key(args []string) string {
	return strings.Join(args, "\x00")
}
