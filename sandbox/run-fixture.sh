#!/usr/bin/env bash
# Runs INSIDE the Lima VM. Detonates one FAKE fixture N times, each in a fresh
# container with fresh honeytokens, and builds its profile.
# Usage: sandbox/run-fixture.sh FIXTURE_VERSION_DIR [RUNS]   (e.g. fixtures/leaks-token/1.0.1)
# Output (in the VM; the repo is mounted read-only): ~/detonate-out/<pkg>-<ver>.*
set -euo pipefail
FIX="$(cd "$1" && pwd)"; RUNS="${2:-3}"
SRC="$(cd "$(dirname "$0")" && pwd)"; REPO="$(dirname "$SRC")"
field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" "$FIX/package.json" | head -1; }
PKG="$(field name)"; VER="$(field version)"
OUT="$HOME/detonate-out"; mkdir -p "$OUT/bin"
D="sudo docker"; NET=detonate-m3; REG=detonate-registry; SINK=detonate-sink; BOX=detonate-box
NODE=node:22-slim
IMAGE="detonate-box:$(sha256sum "$SRC/Dockerfile" | cut -c1-12)"
SELFTEST=100 # actions of each kind per self-test
SUBNET=10.99.0.0/24; REG_IP=10.99.0.10; SINK_IP=10.99.0.53
HOMEDIR=/home/node; APPDIR=$HOMEDIR/app
PATH=$PATH:/usr/local/go/bin

(cd "$REPO" && go build -o "$OUT/bin/detonate" ./cmd/detonate && CGO_ENABLED=0 go build -o "$OUT/bin/sinkhole" ./cmd/sinkhole)

BT_PID=
cleanup() {
  [ -n "$BT_PID" ] && sudo kill -INT "$BT_PID" 2>/dev/null || true
  $D rm -f $BOX $SINK >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

# The box image (built once; needs internet only then).
$D image inspect "$IMAGE" >/dev/null 2>&1 || $D build -q -t "$IMAGE" - < "$SRC/Dockerfile" >/dev/null

# Isolated network (no route out) with the offline registry on it.
$D network inspect $NET >/dev/null 2>&1 || $D network create --internal --subnet $SUBNET $NET >/dev/null
# The registry is rebuilt whenever any fixture changes, so it cannot serve stale code.
FIXHASH="$(cd "$REPO/fixtures" && find . -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum | cut -c1-16)"
if [ "$($D inspect -f '{{.State.Running}} {{index .Config.Labels "fixtures"}}' $REG 2>/dev/null)" != "true $FIXHASH" ]; then
  $D rm -f $REG >/dev/null 2>&1 || true
  $D run -d --name $REG --label "fixtures=$FIXHASH" --network $NET --ip $REG_IP \
    -v "$SRC/verdaccio.yaml:/verdaccio/conf/config.yaml:ro" verdaccio/verdaccio:6 >/dev/null
  for _ in $(seq 30); do $D exec $REG wget -qO- http://localhost:4873/-/ping >/dev/null 2>&1 && break; sleep 1; done
fi

# Publish the fixture (trusted step: npm publish does not run install scripts).
$D run --rm --network $NET --add-host registry:$REG_IP -v "$FIX:/pkg:ro" $NODE sh -c "
  cp -r /pkg /tmp/p && cd /tmp/p && echo '//registry:4873/:_authToken=fake' > .npmrc
  [ \"\$(npm view $PKG@$VER version --registry http://registry:4873 2>/dev/null)\" = '$VER' ] ||
  npm publish --tag fixture-$VER --registry http://registry:4873 >/dev/null 2>&1" || { echo "publish failed" >&2; exit 1; }

LOGS=()
for RUN in $(seq "$RUNS"); do
  cleanup
  W="$OUT/work"; sudo rm -rf "$W"; mkdir -p "$W/sink"
  rand() { openssl rand -hex 18; }
  T_NPM="npm_$(rand)"; T_AWS="$(rand)"; T_SSH="$(rand)"; T_GH="ghp_$(rand)"
  printf 'npmrc=%s\naws_credentials=%s\nssh_key=%s\ngithub_token=%s\n' "$T_NPM" "$T_AWS" "$T_SSH" "$T_GH" > "$W/sink/tokens"
  printf 'nameserver %s\n' $SINK_IP > "$W/resolv.conf"

  # 1. The fake internet.
  $D run -d --name $SINK --network $NET --ip $SINK_IP -v "$OUT/bin/sinkhole:/sinkhole:ro" -v "$W/sink:/data" $NODE \
    /sinkhole -ip $SINK_IP -tokens /data/tokens -log /data/log.jsonl -ca /data/ca.pem >/dev/null
  for _ in $(seq 50); do [ -s "$W/sink/ca.pem" ] && break; sleep 0.1; done
  [ -s "$W/sink/ca.pem" ] || { echo "sinkhole did not start" >&2; $D logs $SINK >&2; exit 1; }

  # 2. A fresh box: no capabilities, DNS pointed at the sinkhole, bait planted.
  $D run -d --name $BOX --network $NET --add-host registry:$REG_IP --user node --cap-drop ALL \
    --security-opt no-new-privileges --pids-limit 256 --memory 1g \
    -v "$W/resolv.conf:/etc/resolv.conf:ro" -v "$W/sink/ca.pem:/etc/sandbox-ca.pem:ro" \
    -e NODE_EXTRA_CA_CERTS=/etc/sandbox-ca.pem -e npm_config_update_notifier=false "$IMAGE" sleep 600 >/dev/null
  $D exec $BOX sh -c "mkdir -p $APPDIR $HOMEDIR/.aws $HOMEDIR/.ssh && cd $APPDIR && npm init -y >/dev/null
    printf 'registry=http://registry:4873/\n//registry:4873/:_authToken=%s\n' '$T_NPM' > $HOMEDIR/.npmrc
    printf '[default]\naws_access_key_id=AKIAFAKEFAKEFAKE0000\naws_secret_access_key=%s\n' '$T_AWS' > $HOMEDIR/.aws/credentials
    printf -- '-----BEGIN OPENSSH PRIVATE KEY-----\n%s\n-----END OPENSSH PRIVATE KEY-----\n' '$T_SSH' > $HOMEDIR/.ssh/id_ed25519"

  $D exec -i $BOX sh -c 'cat > /tmp/detonate-selftest.js' < "$SRC/selftest.js"

  # Connections to bare IP addresses skip DNS. Inside the box's own network
  # namespace (which the box cannot change), send all outbound TCP to the sinkhole.
  BOXPID="$($D inspect -f '{{.State.Pid}}' $BOX)"
  sudo nsenter -t "$BOXPID" -n ip route add default dev eth0
  sudo nsenter -t "$BOXPID" -n iptables -t nat -A OUTPUT -p tcp ! -d $SUBNET -m addrtype ! --dst-type LOCAL -j DNAT --to-destination $SINK_IP

  # 3. Observe, then run install and import as separate execs.
  CID="$($D inspect -f '{{.Id}}' $BOX)"
  CG="/sys/fs/cgroup/system.slice/docker-$CID.scope"
  [ -d "$CG" ] || { echo "cgroup not found: $CG" >&2; exit 1; }
  sed "s#__CGROUP__#$CG#g" "$SRC/observer.bt" > "$W/observer.bt"
  BASE="$OUT/$PKG-$VER.run$RUN"
  : > "$W/bt.err"
  sudo env BPFTRACE_MAX_STRLEN=200 bpftrace -f json "$W/observer.bt" > "$BASE.raw.json" 2>"$W/bt.err" &
  BT_PID=$!
  for _ in $(seq 100); do grep -q attached_probes "$BASE.raw.json" 2>/dev/null && break; sleep 0.2; done
  grep -q attached_probes "$BASE.raw.json" || { echo "observer did not attach:" >&2; cat "$W/bt.err" >&2; exit 1; }
  sleep 0.5
  # The time limit wraps docker exec from outside: a `timeout` process inside the
  # box would become the parent of everything and be mistaken for the tooling.
  # A process that outlives the limit dies with the container.
  EX="sudo timeout"
  IN="docker exec --workdir $APPDIR -e GITHUB_TOKEN=$T_GH $BOX"
  SELF="$EX 60 $IN node /tmp/detonate-selftest.js $SELFTEST"
  $SELF || { echo "self-test did not run" >&2; exit 1; }
  $EX 120 $IN npm install --no-audit --no-fund "$PKG@$VER" >"$W/install.log" 2>&1 || { echo "install failed:" >&2; cat "$W/install.log" >&2; exit 1; }
  sleep 1
  $EX 30 $IN node -e "require(\"$PKG\")" >"$W/import.log" 2>&1 || echo "import exited non-zero (recorded anyway)" >&2
  sleep 1
  $SELF || { echo "self-test did not run" >&2; exit 1; }
  sleep 1
  sudo kill -INT "$BT_PID" 2>/dev/null || true; wait "$BT_PID" 2>/dev/null || true; BT_PID=
  if grep -q lost_events "$BASE.raw.json"; then echo "observer reported lost events in run $RUN; not trusting it" >&2; exit 1; fi

  # 4. Merge observer, sinkhole and package.json into one event log.
  cp "$W/sink/log.jsonl" "$BASE.sinkhole.jsonl"
  "$OUT/bin/detonate" translate -selftest $SELFTEST -package "$PKG" -version "$VER" -run "$RUN" -home $HOMEDIR -app-dir $APPDIR \
    -honeytoken "$HOMEDIR/.npmrc=npmrc" -honeytoken "$HOMEDIR/.aws/credentials=aws_credentials" \
    -honeytoken "$HOMEDIR/.ssh/id_ed25519=ssh_key" \
    -sinkhole-log "$BASE.sinkhole.jsonl" -sinkhole-ip $SINK_IP -package-json "$FIX/package.json" \
    -o "$BASE.jsonl" "$BASE.raw.json"
  LOGS+=("$BASE.jsonl")
  echo "run $RUN: $(wc -l < "$BASE.jsonl") events"
done

"$OUT/bin/detonate" profile -o "$OUT/$PKG-$VER.profile.json" "${LOGS[@]}"
echo "profile: $OUT/$PKG-$VER.profile.json ($(grep -o 'sha256:[0-9a-f]*' "$OUT/$PKG-$VER.profile.json"))"
