#!/bin/bash
# Records the Gerrit replies that internal/cli's tests replay into
# internal/cli/testdata/gerrit/, from a fresh, seeded Docker Gerrit (scripts/itest.sh), so the
# fixtures match what a real server sends. Run it after changing testing/seed/gerrit.seed or
# the Gerrit version, then `go test ./internal/cli/ -update` and check the golden diffs.
# Usage: scripts/record_fixtures.sh
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

GERRIT_RECORD=1 scripts/itest.sh -run '^TestRecordFixtures$' -v
