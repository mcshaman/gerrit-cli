#!/bin/bash
# Checks gerrit against a newer Gerrit than the pinned one the fixtures were recorded from:
# runs the integration tests on that image, re-records internal/cli/testdata/gerrit/ from it
# and runs internal/cli's golden tests on the new recordings, so a change in what Gerrit sends
# shows up as a failing test. The golden tests use the newer Gerrit's own golden files where
# it gives different output (internal/golden). Prints how the recordings differ, then puts
# the committed ones back. CI runs it nightly.
#
# Usage: scripts/itest_latest.sh [--update] [image]
#   e.g. scripts/itest_latest.sh gerritcodereview/gerrit:3.16.0
#   --update  write the golden files for the image's Gerrit version where its output differs,
#             e.g. internal/cli/testdata/change_list_json.gerrit-3.16.golden, instead of
#             failing; review and commit them
#   image     defaults to gerritcodereview/gerrit:latest
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly fixtures='internal/cli/testdata/gerrit'

go_test_args=(
	-count=1
	./internal/cli/
)
if [ "${1:-}" = --update ]; then
	go_test_args+=(-update)
	shift
fi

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
gerrit_version="$(sed -n 's/^gerrit version //p' "$fixtures/version.txt")"
echo "Recordings from $GERRIT_IMAGE (Gerrit $gerrit_version) that differ from the committed ones:"
git --no-pager diff --stat -- "$fixtures"
GOLDEN_GERRIT_VERSION="$gerrit_version" go test "${go_test_args[@]}"
echo "gerrit works with $GERRIT_IMAGE."
