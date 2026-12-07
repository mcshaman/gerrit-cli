#!/bin/bash
# Regenerates the command reference in docs/commands/ from the Cobra commands.
# Run it after changing any command, flag or help text, and commit the result.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

go run ./internal/tools/gendocs docs/commands
echo 'Regenerated docs/commands/'
