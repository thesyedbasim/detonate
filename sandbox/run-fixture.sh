#!/usr/bin/env bash
# Runs INSIDE the Lima VM. Installs one FAKE fixture offline in a container and
# records raw events. Usage: sandbox/run-fixture.sh FIXTURE_DIR [RUN_NUMBER]
# Output (in the VM, not the repo, which is read-only): ~/detonate-out/<pkg>-<ver>.run<N>.jsonl
set -euo pipefail
FIX="$(cd "$1" && pwd)"; RUN="${2:-1}"
SRC="$(cd "$(dirname "$0")" && pwd)"
PKG="$(node_field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" "$FIX/package.json" | head -1; }; node_field name)"
VER="$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$FIX/package.json" | head -1)"
OUT="$HOME/detonate-out"; mkdir -p "$OUT"
D="sudo docker"; NET=detonate-net; REG=detonate-registry; BOX=detonate-box
NODE=node:22-slim

cleanup() { $D rm -f "$BOX" >/dev/null 2>&1 || true; [ -n "${BT_PID:-}" ] && sudo kill "$BT_PID" 2>/dev/null || true; }
trap cleanup EXIT
cleanup

# 1. Isolated network (no route out) and the offline registry on it.
$D network inspect $NET >/dev/null 2>&1 || $D network create --internal $NET >/dev/null
if ! $D ps --format '{{.Names}}' | grep -qx $REG; then
  $D rm -f $REG >/dev/null 2>&1 || true
  $D run -d --name $REG --network $NET --network-alias registry \
    -v "$SRC/verdaccio.yaml:/verdaccio/conf/config.yaml:ro" verdaccio/verdaccio:6 >/dev/null
  for _ in $(seq 30); do $D exec $REG wget -qO- http://localhost:4873/-/ping >/dev/null 2>&1 && break; sleep 1; done
fi

# 2. Publish the fixture (trusted step: npm publish does not run install scripts).
if ! $D run --rm --network $NET -v "$FIX:/pkg:ro" $NODE sh -c \
  "cp -r /pkg /tmp/p && cd /tmp/p && echo '//registry:4873/:_authToken=fake' > .npmrc && npm view $PKG@$VER version --registry http://registry:4873 2>/dev/null | grep -q $VER || npm publish --registry http://registry:4873 >/dev/null"; then
  echo "publish failed" >&2; exit 1
fi

# 3. Start the sandbox box idle, find its cgroup, start the observer, then run the work.
HOMEDIR=/home/node; APPDIR=$HOMEDIR/app
$D run -d --name $BOX --network $NET --user node --cap-drop ALL --security-opt no-new-privileges \
  --pids-limit 256 --memory 1g $NODE sleep 600 >/dev/null
$D exec $BOX sh -c "mkdir -p $APPDIR $HOMEDIR/.aws && echo 'registry=http://registry:4873/' > $HOMEDIR/.npmrc && echo '//registry:4873/:_authToken=FAKE-HONEYTOKEN-npmrc' >> $HOMEDIR/.npmrc && printf '[default]\naws_access_key_id=AKIAFAKEFAKEFAKE0000\n' > $HOMEDIR/.aws/credentials"
CID="$($D inspect -f '{{.Id}}' $BOX)"
CG="/sys/fs/cgroup/system.slice/docker-$CID.scope"
[ -d "$CG" ] || { echo "cgroup not found: $CG" >&2; exit 1; }
sed "s#__CGROUP__#$CG#g" "$SRC/observer.bt" > "$OUT/observer.run.bt"
RAW="$OUT/$PKG-$VER.run$RUN.raw.json"
sudo env BPFTRACE_MAX_STRLEN=200 bpftrace -f json "$OUT/observer.run.bt" > "$RAW" 2>"$OUT/bpftrace.err" &
BT_PID=$!
for _ in $(seq 50); do grep -q . "$OUT/bpftrace.err" 2>/dev/null && break; sleep 0.2; done
sleep 1
$D exec --workdir $APPDIR $BOX sh -c "npm init -y >/dev/null; npm install --no-audit --no-fund $PKG@$VER >/dev/null 2>&1; node -e 'require(\"$PKG\")'" || true
sleep 1
sudo kill -INT "$BT_PID" 2>/dev/null || true; wait "$BT_PID" 2>/dev/null || true; BT_PID=
echo "raw events: $RAW ($(wc -l < "$RAW") lines)"

# 4. Translate to the raw event log the analysis core reads.
(cd /detonate && go run ./cmd/detonate translate -package "$PKG" -version "$VER" -run "$RUN" \
  -home $HOMEDIR -app-dir $APPDIR \
  -honeytoken "$HOMEDIR/.npmrc=npmrc" -honeytoken "$HOMEDIR/.aws/credentials=aws_credentials" \
  -o "$OUT/$PKG-$VER.run$RUN.jsonl" "$RAW")
echo "event log: $OUT/$PKG-$VER.run$RUN.jsonl"
