#!/bin/bash
# Runs every test with the race detector and fails when statement coverage of internal/
# (internal/tools/ excluded) is under the minimum.
# COVERAGE_MIN overrides the 80% minimum. For a narrower run use go test directly, e.g.
#   go test -run TestVersion ./internal/cli/
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly COVERAGE_MIN="${COVERAGE_MIN:-80}"

profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT

check_coverage() {
	local total
	total="$(go tool cover -func="$profile" | awk '/^total:/ { sub(/%/, "", $NF); print $NF }')"
	if ! awk -v total="$total" -v min="$COVERAGE_MIN" 'BEGIN { exit !(total + 0 >= min + 0) }'; then
		echo "Coverage is ${total}%, below the ${COVERAGE_MIN}% minimum." >&2
		return 1
	fi
	echo "Coverage is ${total}% (minimum ${COVERAGE_MIN}%)."
}

coverpkg="$(go list ./internal/... | grep -v /internal/tools/ | paste -sd, -)"
go test -race -coverpkg="$coverpkg" -coverprofile="$profile" ./...
check_coverage
