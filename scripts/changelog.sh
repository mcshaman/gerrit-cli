#!/bin/bash
# Regenerates CHANGELOG.md from the commit history with git-cliff (in Docker).
# Usage: scripts/changelog.sh [vX.Y.Z]   (pass the version just before tagging a release)
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly image='orhunp/git-cliff:2.14.2'
args=(--output CHANGELOG.md)
if [ $# -gt 0 ]; then
	args+=(--tag "$1")
fi

docker run \
	--rm \
	-u "$(id -u):$(id -g)" \
	-v "$PROJECT_DIR:/app" \
	-w /app \
	-e HOME=/tmp \
	"$image" \
	"${args[@]}"
