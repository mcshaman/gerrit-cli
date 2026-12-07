package gerrit_test

import (
	"errors"
	"testing"

	"github.com/mcshaman/gerrit-cli/internal/gerrit"
	"github.com/mcshaman/gerrit-cli/internal/gerrit/gerrittest"
)

func TestServerVersion(t *testing.T) {
	fake := gerrittest.New().Reply("gerrit version 3.14.6\n", "version")

	got, err := gerrit.ServerVersion(t.Context(), fake)
	if err != nil {
		t.Fatalf("ServerVersion() error = %v", err)
	}
	if got != "3.14.6" {
		t.Fatalf("ServerVersion() = %q, want %q", got, "3.14.6")
	}
}

func TestServerVersionErrors(t *testing.T) {
	errDown := errors.New("connection refused")
	tests := []struct {
		name string
		fake *gerrittest.Fake
	}{
		{"transport error", gerrittest.New().Fail(errDown, "version")},
		{"empty reply", gerrittest.New().Reply("\n", "version")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := gerrit.ServerVersion(t.Context(), tt.fake); err == nil {
				t.Fatal("ServerVersion() error = nil, want an error")
			}
		})
	}
}
