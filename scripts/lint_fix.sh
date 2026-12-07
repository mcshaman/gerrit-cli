#!/bin/bash
# Formats code, applies lint fixes and tidies go.mod files, then lints.
set -eufo pipefail

SCRIPTS_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
cd "$SCRIPTS_DIR"

./lint.sh fix
