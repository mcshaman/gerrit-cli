#!/bin/bash
# Prints the release notes for one version, generated from the commit history with git-cliff
# (in Docker). The release workflow passes them to GoReleaser for the GitHub Release.
# Usage: scripts/release_notes.sh vX.Y.Z   (the tag being released; it needn't exist yet)
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

if [ $# -ne 1 ]; then
	echo 'Usage: scripts/release_notes.sh vX.Y.Z' >&2
	exit 2
fi
readonly version="$1"
readonly image='orhunp/git-cliff:2.14.2'

# The version's section only: the commits since the previous tag.
range='--unreleased'
if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then
	range='--current'
fi

docker run \
	--rm \
	-u "$(id -u):$(id -g)" \
	-v "$PROJECT_DIR:/app" \
	-w /app \
	-e HOME=/tmp \
	"$image" \
	"$range" --tag "$version" --strip header
