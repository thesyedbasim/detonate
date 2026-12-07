#!/usr/bin/env bash
# Runs INSIDE the VM, once (needs internet). Installs what the sandbox needs:
# Docker, bpftrace and gVisor (runsc, from gVisor's official apt repository), and
# registers a Docker runtime that sends gVisor's trace feed to Detonate.
set -euo pipefail
SRC="$(cd "$(dirname "$0")" && pwd)"
sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq docker.io bpftrace gnupg curl >/dev/null
curl -fsSL https://gvisor.dev/archive.key | sudo gpg --yes --dearmor -o /usr/share/keyrings/gvisor-archive-keyring.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/gvisor-archive-keyring.gpg] https://storage.googleapis.com/gvisor/releases release main" |
  sudo tee /etc/apt/sources.list.d/gvisor.list >/dev/null
sudo apt-get update -qq && sudo apt-get install -y -qq runsc >/dev/null
sudo install -D -m 644 "$SRC/gvisor-session.json" /etc/detonate/gvisor-session.json
sudo tee /etc/docker/daemon.json >/dev/null <<'JSON'
{
  "runtimes": {
    "runsc-detonate": {
      "path": "/usr/bin/runsc",
      "runtimeArgs": ["--reproduce-nat", "--pod-init-config=/etc/detonate/gvisor-session.json"]
    }
  }
}
JSON
sudo systemctl restart docker
sudo docker pull -q node:22-slim
sudo docker pull -q verdaccio/verdaccio:6
runsc --version | head -1
echo "sandbox ready"
