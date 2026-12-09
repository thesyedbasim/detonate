#!/usr/bin/env bash
# Runs INSIDE the VM. Detonates and compares every release in a list of real,
# HARMLESS npm packages. One that fails is recorded and the rest still run.
# Usage: sandbox/run-batch.sh LIST [RUNS]
# LIST has one release per line, "#" for comments:
#   NAME NEW_VERSION BASELINE_VERSION [OLDER_VERSION ...]    (baselines newest first)
# Output: <out>/<name>-<version>.report.json per release and <out>/batch.tsv,
# where <out> is $DETONATE_OUT or ~/detonate-real.
set -euo pipefail
[ $# -ge 1 ] && [ -f "$1" ] || { echo "usage: sandbox/run-batch.sh LIST [RUNS]" >&2; exit 2; }
LIST="$1"; RUNS="${2:-3}"
SRC="$(cd "$(dirname "$0")" && pwd)"
export DETONATE_OUT="${DETONATE_OUT:-$HOME/detonate-real}"
OUT="$DETONATE_OUT"; mkdir -p "$OUT/logs"
SUMMARY="$OUT/batch.tsv"
printf 'package\tversion\tstatus\tverdict\tscore\tseconds\tnote\n' >"$SUMMARY"
failed=0

record() { # status verdict score note
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$pkg" "$new" "$1" "$2" "$3" "$((SECONDS - started))" "$4" >>"$SUMMARY"
  echo "$pkg $new: $1 $2 $3 $4"
}

while read -r pkg new baselines <&3; do
  case "$pkg" in ""|\#*) continue ;; esac
  started=$SECONDS
  stem="${pkg//\//__}-$new"
  rm -f "${OUT:?}/${stem:?}.report.json" # never leave an earlier answer behind a failure
  if [ -z "$baselines" ]; then record failed - - "no baseline version listed"; failed=1; continue; fi

  args=(); broken=; installs=
  for ver in $new $baselines; do
    vstem="${pkg//\//__}-$ver"
    log="$OUT/logs/$vstem.log"
    if ! bash "$SRC/run-fixture.sh" "$pkg@$ver" "$RUNS" >"$log" 2>&1 </dev/null; then
      broken="$ver did not run, see logs/$vstem.log"; break
    fi
    [ ! -f "$OUT/$vstem.install-failed" ] || installs="$installs $ver"
    [ "$ver" = "$new" ] || args+=(-baseline "$OUT/$vstem.profile.json")
  done
  if [ -n "$broken" ]; then record failed - - "$broken"; failed=1; continue; fi

  rc=0
  "$OUT/bin/detonate" compare -json -new "$OUT/$stem.profile.json" "${args[@]}" >"$OUT/$stem.report.json" || rc=$?
  if [ "$rc" -gt 1 ]; then rm -f "${OUT:?}/${stem:?}.report.json"; record failed - - "compare failed"; failed=1; continue; fi
  verdict="$(sed -n 's/^  "verdict": "\([a-z]*\)",$/\1/p' "$OUT/$stem.report.json")"
  score="$(sed -n 's/^  "score": \([0-9]*\),$/\1/p' "$OUT/$stem.report.json")"
  if [ -n "$installs" ]; then
    record install_failed "$verdict" "$score" "npm install failed for:$installs"
  else
    record ok "$verdict" "$score" ""
  fi
done 3<"$LIST"

echo; cat "$SUMMARY"
exit "$failed"
