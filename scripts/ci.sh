#!/bin/bash
# Runs everything the GitHub Actions workflow runs, in the same order. Needs Docker for the
# integration tests and the snapshot build.
set -eufo pipefail

SCRIPTS_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
cd "$SCRIPTS_DIR"

step() {
	echo
	echo "==> $1"
}

step 'Lint'
./lint.sh
step 'Vulnerability audit'
./audit.sh
step 'Tests'
./test.sh
step 'Integration tests (Docker Gerrit)'
./itest.sh
step 'Release archives (snapshot)'
./snapshot.sh

echo
echo 'All CI checks passed.'
