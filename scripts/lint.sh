#!/bin/bash
# Lints everything CI lints: Go formatting and golangci-lint, tidy go.mod files and shell scripts.
# Usage: scripts/lint.sh [fix]   ("fix" formats code, applies golangci-lint fixes and tidies
# go.mod first; scripts/lint_fix.sh is the shortcut)
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly GO_TOOL=(go tool -modfile=tools/go.mod)
readonly MODE="${1:-check}"

case "$MODE" in
check) ;;
fix)
	echo 'Formatting Go code, applying lint fixes and tidying go.mod files'
	"${GO_TOOL[@]}" golangci-lint fmt ./...
	"${GO_TOOL[@]}" golangci-lint run --fix ./... || true
	go mod tidy
	(cd tools && go mod tidy)
	;;
*)
	echo "usage: $0 [fix]" >&2
	exit 2
	;;
esac

echo 'Checking Go formatting'
"${GO_TOOL[@]}" golangci-lint fmt --diff ./...

echo 'Running golangci-lint'
"${GO_TOOL[@]}" golangci-lint run ./...

echo 'Checking go.mod files are tidy'
go mod tidy -diff
(cd tools && go mod tidy -diff)

echo 'Running shellcheck'
mapfile -t shell_files < <(
	{
		find scripts .githooks -type f
		find docker -type f -name '*.sh'
	} | sort
)
shellcheck "${shell_files[@]}"
