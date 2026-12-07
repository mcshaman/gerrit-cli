#!/bin/bash
# Integration tests: starts a fresh, seeded Gerrit (scripts/gerrit_up.sh under its own
# compose project and ports, so it never touches your dev instance), runs the tests tagged
# "integration" against it, then removes it.
# Usage: scripts/itest.sh [go test flags...]   e.g. scripts/itest.sh -run TestChange -v
# GERRIT_ITEST_PROJECT, GERRIT_ITEST_HTTP_PORT and GERRIT_ITEST_SSH_PORT run it beside another run.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

export GERRIT_DEV_PROJECT="${GERRIT_ITEST_PROJECT:-gerrit-cli-itest}"
export GERRIT_HTTP_PORT="${GERRIT_ITEST_HTTP_PORT:-18081}"
export GERRIT_SSH_PORT="${GERRIT_ITEST_SSH_PORT:-29420}"
# These would override the config file and could point the tests at a real server.
unset GERRIT_HOST GERRIT_PORT GERRIT_USER GERRIT_SSH_COMMAND
# shellcheck source=scripts/lib/gerrit_dev.sh
source scripts/lib/gerrit_dev.sh

cleanup() {
	scripts/gerrit_down.sh >/dev/null 2>&1
}
trap cleanup EXIT

cleanup
scripts/gerrit_up.sh
GERRIT_CONFIG="$config_file" GERRIT_ITEST=1 go test \
	-tags integration \
	-count=1 \
	"$@" \
	./internal/itest/
