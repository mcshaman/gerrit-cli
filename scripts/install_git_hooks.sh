#!/bin/bash
# Points git at the repo's hooks: no pushes to main.
# Run once per clone.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

git config core.hooksPath .githooks
echo 'Git hooks installed from .githooks/'
