#!/bin/bash
# Builds bin/gerrit for this machine. Release archives come from scripts/snapshot.sh.
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"

go build -trimpath -o bin/gerrit ./cmd/gerrit
echo "Built bin/gerrit: $(bin/gerrit version --client)"
