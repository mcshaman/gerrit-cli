#!/bin/bash
# Checks the code and its dependencies for known vulnerabilities with govulncheck.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

go tool -modfile=tools/go.mod govulncheck ./...
