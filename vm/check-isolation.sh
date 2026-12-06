#!/usr/bin/env bash
# Run inside the VM. Fails if anything other than the repo is shared from the Mac,
# or if the repo mount is writable.
set -uo pipefail
fail=0
echo "== Host shares visible in the VM (virtiofs / 9p / sshfs / fuse):"
shares="$(findmnt -rn -o TARGET,FSTYPE,OPTIONS | awk '$2 ~ /^(virtiofs|9p|sshfs|fuse|fuse\..*)$/')"
echo "${shares:-<none>}"
count="$(printf '%s\n' "$shares" | grep -c . || true)"
if [ "$count" -ne 1 ] || ! printf '%s' "$shares" | grep -q '^/detonate '; then
  echo "FAIL: expected exactly one share, at /detonate"; fail=1
fi
if printf '%s' "$shares" | grep '^/detonate ' | grep -qw rw; then
  echo "FAIL: /detonate is mounted read-write"; fail=1
fi
if touch /detonate/.write-test 2>/dev/null; then
  rm -f /detonate/.write-test; echo "FAIL: could write into /detonate"; fail=1
else
  echo "ok: /detonate is read-only"
fi
if [ -d "/Users" ] && [ -n "$(ls -A /Users 2>/dev/null)" ]; then
  echo "FAIL: /Users is visible in the VM"; fail=1
else
  echo "ok: Mac home folders not visible"
fi
if [ -n "${SSH_AUTH_SOCK:-}" ]; then echo "FAIL: SSH agent is forwarded"; fail=1; else echo "ok: no SSH agent forwarded"; fi
[ "$fail" -eq 0 ] && echo "PASS: isolation checks" || echo "ISOLATION CHECKS FAILED"
exit "$fail"
