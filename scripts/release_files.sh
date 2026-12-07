#!/bin/bash
# Generates what the release archives and packages ship besides the binary into build/
# (gitignored): the man pages and the bash, zsh and fish completion scripts. GoReleaser runs it
# before building (.goreleaser.yaml); run it by hand to look at them.
# Usage: scripts/release_files.sh [version [unix time]]   e.g. scripts/release_files.sh v0.10.0 1764900000
# The version defaults to "dev" and the time, which dates the man pages, to now.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly version="${1:-dev}"
readonly date="${2:-$(date +%s)}"
readonly out='build'

rm -rf "$out"
mkdir -p "$out/completions"

go run ./internal/tools/gendocs \
	-man \
	-version "$version" \
	-date "$date" \
	"$out/man"

# Build once instead of a go run per shell. No GERRIT_* settings: the scripts don't use them.
go build -o "$out/gerrit" ./cmd/gerrit
GERRIT_CONFIG=/dev/null "$out/gerrit" completion bash >"$out/completions/gerrit.bash"
GERRIT_CONFIG=/dev/null "$out/gerrit" completion zsh >"$out/completions/_gerrit"
GERRIT_CONFIG=/dev/null "$out/gerrit" completion fish >"$out/completions/gerrit.fish"
rm "$out/gerrit"

echo "Wrote $out/man/ and $out/completions/"
