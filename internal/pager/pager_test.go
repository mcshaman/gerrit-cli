package pager_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/pager"
)

func TestOff(t *testing.T) {
	for command, want := range map[string]bool{
		"":        true,
		"  ":      true,
		"cat":     true,
		" cat ":   true,
		"less":    false,
		"less -S": false,
		"cat -v":  false,
	} {
		if got := pager.Off(command); got != want {
			t.Errorf("Off(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestEnv(t *testing.T) {
	got := pager.Env([]string{"HOME=/home/alice"})
	if want := []string{"HOME=/home/alice", "LESS=FRX", "LV=-c"}; !slices.Equal(got, want) {
		t.Errorf("Env() = %q, want %q", got, want)
	}
	// The user's own settings stay as they are.
	got = pager.Env([]string{"LESS=-S", "LV=-z"})
	if want := []string{"LESS=-S", "LV=-z"}; !slices.Equal(got, want) {
		t.Errorf("Env(user settings) = %q, want %q", got, want)
	}
}

func TestStartPagesOutput(t *testing.T) {
	var out bytes.Buffer
	p, err := pager.Start("tr a-z A-Z", &out, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("hello\n")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if out.String() != "HELLO\n" {
		t.Fatalf("paged output = %q, want HELLO", out.String())
	}
}

func TestStartGetsLessDefaults(t *testing.T) {
	t.Setenv("LESS", "")
	var out bytes.Buffer
	p, err := pager.Start(`echo "$LESS"`, &out, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	// LESS is set, if empty, so the user's choice stands.
	if out.String() != "\n" {
		t.Fatalf("LESS in the pager = %q, want the user's empty value", out.String())
	}
}

func TestWriteAfterQuitIsDropped(t *testing.T) {
	p, err := pager.Start("true", &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	// More than a pipe holds, so a write meets the closed pipe.
	chunk := []byte(strings.Repeat("x", 64*1024))
	for range 32 {
		if n, err := p.Write(chunk); err != nil || n != len(chunk) {
			t.Fatalf("Write() = %d, %v; want the output dropped quietly", n, err)
		}
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestCloseReportsFailedPager(t *testing.T) {
	var errOut bytes.Buffer
	p, err := pager.Start("no-such-pager-xyz", &bytes.Buffer{}, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	err = p.Close()
	if err == nil || !strings.Contains(err.Error(), "--no-pager") {
		t.Fatalf("Close() error = %v, want one saying how to turn the pager off", err)
	}
}
