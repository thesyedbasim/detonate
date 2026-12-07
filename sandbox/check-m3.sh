#!/usr/bin/env bash
# Runs INSIDE the VM. M3's "done when": a token touch and a token leak are
# detected, and the stable set is identical across reruns.
set -euo pipefail
SRC="$(cd "$(dirname "$0")" && pwd)"; FIX="$SRC/../fixtures"; OUT="$HOME/detonate-out"
fail=0
hash_of() { grep -o 'sha256:[0-9a-f]*' "$OUT/$1.profile.json"; }
for f in color-utils-1.0.0 color-utils-1.0.1 http-helpers-0.9.0 http-helpers-0.9.1; do
  bash "$SRC/run-fixture.sh" "$FIX/$f" 3
done
for pair in "color-utils 1.0.0 1.0.1 canary.touch" "http-helpers 0.9.0 0.9.1 canary.leak:github_token"; do
  read -r pkg old new want <<<"$pair"
  rc=0
  report="$("$OUT/bin/detonate" compare -new "$OUT/$pkg-$new.profile.json" -baseline "$OUT/$pkg-$old.profile.json")" || rc=$?
  echo; echo "$report"
  if [ "$rc" = 1 ] && grep -q "$want" <<<"$report"; then echo "ok: $pkg flagged with $want"; else echo "FAIL: $pkg expected flag with $want"; fail=1; fi
done
echo
for f in color-utils-1.0.1 http-helpers-0.9.1; do
  first="$(hash_of "$f")"
  bash "$SRC/run-fixture.sh" "$FIX/$f" 3 >/dev/null
  if [ "$(hash_of "$f")" = "$first" ]; then echo "ok: $f stable set identical on rerun"; else echo "FAIL: $f stable set changed"; fail=1; fi
done
[ "$fail" = 0 ] && echo "PASS: M3 checks" || echo "M3 CHECKS FAILED"
exit "$fail"
