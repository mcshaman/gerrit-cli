package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestGetUsesLinkerValues(t *testing.T) {
	version, commit, date = "v1.2.3", "0123456789abcdef", "2026-12-07T10:00:00Z"
	t.Cleanup(func() { version, commit, date = "", "", "" })

	got := Get()
	want := Info{Version: "v1.2.3", Commit: "0123456789abcdef", Date: "2026-12-07T10:00:00Z"}
	if got != want {
		t.Fatalf("Get() = %+v, want %+v", got, want)
	}
}

func TestGetFallsBackToBuildInfo(t *testing.T) {
	if got := Get(); got.Version == "" {
		t.Fatal("Get() returned an empty version")
	}
}

func TestFromBuildInfo(t *testing.T) {
	tests := []struct {
		name string
		bi   debug.BuildInfo
		want Info
	}{
		{
			name: "tagged module with VCS data",
			bi: debug.BuildInfo{
				Main: debug.Module{Version: "v0.1.0"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "abc"},
					{Key: "vcs.time", Value: "2026-12-07T10:00:00Z"},
					{Key: "GOOS", Value: "linux"},
				},
			},
			want: Info{Version: "v0.1.0", Commit: "abc", Date: "2026-12-07T10:00:00Z"},
		},
		{
			name: "devel build",
			bi:   debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			want: Info{Version: "dev"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fromBuildInfo(&tt.bi); got != tt.want {
				t.Fatalf("fromBuildInfo() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestString(t *testing.T) {
	tests := []struct {
		info Info
		want string
	}{
		{Info{Version: "dev"}, "dev"},
		{Info{Version: "v0.1.0", Commit: "0123456789"}, "v0.1.0 (commit 0123456)"},
		{Info{Version: "v0.1.0", Commit: "abc", Date: "2026-12-07"}, "v0.1.0 (commit abc, built 2026-12-07)"},
		{Info{Version: "v0.1.0", Date: "2026-12-07"}, "v0.1.0 (built 2026-12-07)"},
	}
	for _, tt := range tests {
		if got := tt.info.String(); got != tt.want {
			t.Errorf("%+v.String() = %q, want %q", tt.info, got, tt.want)
		}
	}
}
