#!/bin/bash
# Removes the Gerrit from scripts/gerrit_up.sh with all its data, and its SSH key and
# config files in .gerrit-dev/. Settings: scripts/lib/gerrit_dev.sh.
# Usage: scripts/gerrit_down.sh
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"
# shellcheck source=scripts/lib/gerrit_dev.sh
source scripts/lib/gerrit_dev.sh

docker compose down -v --remove-orphans
rm -rf "$state_dir"
rmdir "$PROJECT_DIR/.gerrit-dev" 2>/dev/null || true
