#!/usr/bin/env bash
# Runs on the Mac. Builds the result pages inside the VM from the sandbox's
# saved results, then copies only those pages to runs/site (gitignored).
# Run sandbox/check-fixtures.sh in the VM first so there are results to show.
# Usage: vm/dashboard.sh
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
VMHOME="$(limactl shell --workdir /detonate detonate printenv HOME)"

limactl shell --workdir /detonate detonate bash -lc \
  'rm -rf ~/detonate-out/site && go run ./cmd/detonate site -in ~/detonate-out -o ~/detonate-out/site'

rm -rf "$REPO/runs/site"
mkdir -p "$REPO/runs"
limactl copy -r "detonate:$VMHOME/detonate-out/site" "$REPO/runs/site"
echo "open $REPO/runs/site/index.html"
