#!/usr/bin/env bash
# Runs on the Mac. Builds the result pages inside the VM from the sandbox's
# saved results, then copies only those pages to runs/site (gitignored).
# Run sandbox/check-fixtures.sh in the VM first so there are results to show.
# Usage: vm/dashboard.sh          fixtures       -> runs/site
#        vm/dashboard.sh real     real packages  -> runs/site-real
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
case "${1:-}" in
  "") RESULTS=detonate-out; SITE=site ;;
  real) RESULTS=detonate-real; SITE=site-real ;;
  *) echo "usage: vm/dashboard.sh [real]" >&2; exit 2 ;;
esac
VMHOME="$(limactl shell --workdir /detonate detonate printenv HOME)"

limactl shell --workdir /detonate detonate bash -lc \
  "rm -rf ~/${RESULTS:?}/site && go run ./cmd/detonate site -in ~/$RESULTS -o ~/$RESULTS/site"

rm -rf "${REPO:?}/runs/${SITE:?}"
mkdir -p "$REPO/runs"
limactl copy -r "detonate:$VMHOME/$RESULTS/site" "$REPO/runs/$SITE"
echo "open $REPO/runs/$SITE/index.html"
