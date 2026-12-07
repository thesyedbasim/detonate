#!/usr/bin/env bash
# Runs INSIDE the VM. Puts every fixture pair through the real sandbox and
# compares the result with its expect.json. Any change of verdict or score fails.
# Usage: sandbox/check-fixtures.sh [NAME...]   (default: all)
set -euo pipefail
SRC="$(cd "$(dirname "$0")" && pwd)"; FIX="$SRC/../fixtures"; OUT="$HOME/detonate-out"
names=("$@"); [ ${#names[@]} -gt 0 ] || names=($(cd "$FIX" && ls -d */ | tr -d /))
fail=0
for name in "${names[@]}"; do
  echo "== $name"
  ran=1
  for ver in 1.0.0 1.0.1; do
    bash "$SRC/run-fixture.sh" "$FIX/$name/$ver" 3 >"$OUT/$name-$ver.log" 2>&1 || { echo "FAIL: sandbox run of $ver failed:"; tail -5 "$OUT/$name-$ver.log"; ran=0; }
  done
  [ "$ran" = 1 ] || { fail=1; continue; }
  rc=0
  "$OUT/bin/detonate" compare -json -new "$OUT/$name-1.0.1.profile.json" -baseline "$OUT/$name-1.0.0.profile.json" >"$OUT/$name.report.json" || rc=$?
  [ "$rc" -le 1 ] || { echo "FAIL: compare failed"; fail=1; continue; }
  python3 -I - "$FIX/$name/expect.json" "$OUT/$name.report.json" <<'PY' || fail=1
import json, sys
want, got = (json.load(open(p)) for p in sys.argv[1:3])
scored = json.dumps((got.get("reasons") or []))
problems = [f"{k}: want {want[k]}, got {got[k]}" for k in ("verdict", "score") if want[k] != got[k]]
problems += [f"no scored or noted reason mentions {m}" for m in want.get("must_report", [])
             if m not in scored + json.dumps(got.get("noted") or [])]
label = "known miss, still missed" if want.get("known_miss") else "ok"
if problems:
    print("FAIL:", "; ".join(problems))
    for r in got.get("reasons") or []:
        print("   ", r)
    sys.exit(1)
print(f"{label}: {got['verdict']} {got['score']}")
PY
done
[ "$fail" = 0 ] && echo "PASS: all fixtures match" || echo "FIXTURE CHECKS FAILED"
exit "$fail"
