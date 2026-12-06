#!/usr/bin/env bash
# Creates and starts the "detonate" Lima VM with ONLY this repo mounted (read-only).
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
limactl create --name=detonate --tty=false \
  --set ".mounts[0].location = \"${REPO}\"" \
  "${REPO}/vm/detonate.yaml"
limactl start detonate
limactl shell --workdir /detonate detonate bash /detonate/vm/check-isolation.sh
