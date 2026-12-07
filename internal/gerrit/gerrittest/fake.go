// Package gerrittest provides a scripted gerrit.Client for tests.
package gerrittest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Fake is a gerrit.Client that answers only the commands it was told about and records
// every call. An unexpected command returns an error, so a test fails loudly when a
// command runs something it shouldn't (for example a write command).
type Fake struct {
	mu      sync.Mutex
	replies map[string]reply
	calls   [][]string
}

type reply struct {
	out []byte
	err error
}

// New returns a Fake with no scripted replies.
func New() *Fake {
	return &Fake{replies: map[string]reply{}}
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

// Calls returns every command run so far, in order.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func key(args []string) string {
	return strings.Join(args, "\x00")
}
