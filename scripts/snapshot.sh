#!/bin/bash
# Builds the Linux release archives and .deb packages into dist/ with GoReleaser, without publishing anything.
# Runs GoReleaser in Docker so it needn't be installed.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

readonly image='goreleaser/goreleaser:v2.20.5'
# GOTOOLCHAIN=auto: the image's Go can be older than go.mod's, so fetch the one go.mod asks for.
docker run \
	--rm \
	-u "$(id -u):$(id -g)" \
	-v "$PROJECT_DIR:/src" \
	-w /src \
	-e HOME=/tmp \
	-e GOCACHE=/tmp/go-cache \
	-e GOPATH=/tmp/go \
	-e GOTOOLCHAIN=auto \
	"$image" \
	release --snapshot --clean
