#!/bin/bash
# Checks gerrit against a newer Gerrit than the one the fixtures were recorded from: runs the
# integration tests on that image, re-records internal/cli/testdata/gerrit/ from it and runs
# internal/cli's golden tests on the new recordings, so a change in what Gerrit sends shows up
# as a failing test. Prints how the recordings differ, then puts the committed ones back.
# CI runs it nightly.
# Usage: scripts/itest_latest.sh [image]   e.g. scripts/itest_latest.sh gerritcodereview/gerrit:3.15.0
# The image defaults to gerritcodereview/gerrit:latest.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly fixtures='internal/cli/testdata/gerrit'

if ! git diff --quiet HEAD -- "$fixtures"; then
	echo "$fixtures has uncommitted changes, which this script would overwrite." >&2
	echo 'Commit or stash them first.' >&2
	exit 1
fi

restore_fixtures() {
	git checkout HEAD -- "$fixtures"
}
trap restore_fixtures EXIT

export GERRIT_IMAGE="${1:-gerritcodereview/gerrit:latest}"
# Its own instance, so it can run beside scripts/itest.sh.
export GERRIT_ITEST_PROJECT=gerrit-cli-latest
export GERRIT_ITEST_HTTP_PORT=18083
export GERRIT_ITEST_SSH_PORT=29422
# Without a pull, docker would reuse whatever image the tag pointed at last time.
docker pull --quiet "$GERRIT_IMAGE"

scripts/itest.sh
scripts/record_fixtures.sh
echo "Recordings from $GERRIT_IMAGE that differ from the committed ones:"
git --no-pager diff --stat -- "$fixtures"
# version.txt holds the server's version, which is meant to differ.
git checkout HEAD -- "$fixtures/version.txt"
go test -count=1 ./internal/cli/
echo "gerrit works with $GERRIT_IMAGE."
