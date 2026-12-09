#!/usr/bin/env bash
# Runs INSIDE the Lima VM. Detonates one package version N times, each in a fresh
# container with fresh honeytokens, and builds its profile.
# Usage: sandbox/run-fixture.sh FIXTURE_VERSION_DIR [RUNS]   (e.g. fixtures/leaks-token/1.0.1)
#        sandbox/run-fixture.sh NAME@VERSION [RUNS]          (a real, HARMLESS npm package)
# A real package is first downloaded, with its dependencies and without running
# any of their scripts, into a private registry; the box then installs offline
# from that. Real packages run under gVisor only. Never give this known malware:
# that belongs on a disposable machine, not this one (docs/DESIGN.md section 10).
# DETONATE_RUNTIME=gvisor (default) runs the box under gVisor and reads its trace
# feed; DETONATE_RUNTIME=docker uses plain Docker and the eBPF observer.
# Output (in the VM; the repo is mounted read-only): <out>/<name>-<version>.*, where
# <out> is $DETONATE_OUT, else ~/detonate-out (fixtures) or ~/detonate-real, and a
# scoped name's "/" is written "__".
set -euo pipefail
RUNS="${2:-3}"
SRC="$(cd "$(dirname "$0")" && pwd)"; REPO="$(dirname "$SRC")"
if [ -d "$1" ]; then
  FIX="$(cd "$1" && pwd)"
  field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" "$FIX/package.json" | head -1; }
  PKG="$(field name)"; VER="$(field version)"
  OUT="${DETONATE_OUT:-$HOME/detonate-out}"
else
  FIX=
  PKG="${1%@*}"; VER="${1##*@}"
  OUT="${DETONATE_OUT:-$HOME/detonate-real}"
  # Both go into shell commands below, so only plain npm names and exact versions.
  [[ "$PKG" =~ ^(@[a-z0-9~-][a-z0-9._~-]*/)?[a-z0-9~-][A-Za-z0-9._~-]*$ ]] &&
    [[ "$VER" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$ ]] ||
    { echo "not a fixture folder or NAME@VERSION: $1" >&2; exit 2; }
fi
STEM="${PKG//\//__}-$VER"
mkdir -p "$OUT/bin"
D="sudo docker"; NET=detonate-m3; REG=detonate-registry; SINK=detonate-sink; BOX=detonate-box
NODE=node:22-slim
IMAGE="detonate-box:$(sha256sum "$SRC/Dockerfile" | cut -c1-12)"
SELFTEST=100 # actions of each kind per self-test
RUNTIME="${DETONATE_RUNTIME:-gvisor}"
case "$RUNTIME" in
  gvisor) OBSERVER=gvisor ;;
  docker) OBSERVER=ebpf ;;
  *) echo "DETONATE_RUNTIME must be gvisor or docker" >&2; exit 1 ;;
esac
[ -n "$FIX" ] || [ "$RUNTIME" = gvisor ] || { echo "real packages run under gVisor only" >&2; exit 2; }
HOLDER=detonate-netns; MIRRORREG=detonate-mirror; FETCHNET=detonate-fetch; GVSOCK=/run/detonate/gvisor.sock
SUBNET=10.99.0.0/24; REG_IP=10.99.0.10; SINK_IP=10.99.0.53
HOMEDIR=/home/node; APPDIR=$HOMEDIR/app
PATH=$PATH:/usr/local/go/bin

(cd "$REPO" && go build -o "$OUT/bin/detonate" ./cmd/detonate && go build -o "$OUT/bin/gvisor-sink" ./cmd/gvisor-sink && CGO_ENABLED=0 go build -o "$OUT/bin/sinkhole" ./cmd/sinkhole)

BT_PID= GS_PID=
cleanup() {
  [ -n "$BT_PID" ] && sudo kill -INT "$BT_PID" 2>/dev/null || true
  $D rm -f $BOX $HOLDER $SINK $MIRRORREG >/dev/null 2>&1 || true
  [ -n "$GS_PID" ] && sudo kill "$GS_PID" 2>/dev/null || true
  BT_PID= GS_PID=
}
trap cleanup EXIT
cleanup

# The box image (built once; needs internet only then).
$D image inspect "$IMAGE" >/dev/null 2>&1 || $D build -q -t "$IMAGE" - < "$SRC/Dockerfile" >/dev/null

# Isolated network (no route out) with the offline registry on it.
$D network inspect $NET >/dev/null 2>&1 || $D network create --internal --subnet $SUBNET $NET >/dev/null

wait_registry() {
  for _ in $(seq 60); do $D exec "$1" wget -qO- http://127.0.0.1:4873/-/ping >/dev/null 2>&1 && return; sleep 1; done
  echo "registry $1 did not start" >&2; exit 1
}
if [ -n "$FIX" ]; then
  # The registry is rebuilt whenever any fixture changes, so it cannot serve stale code.
  FIXHASH="$(cd "$REPO/fixtures" && find . -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum | cut -c1-16)"
  if [ "$($D inspect -f '{{.State.Running}} {{index .Config.Labels "fixtures"}}' $REG 2>/dev/null)" != "true $FIXHASH" ]; then
    $D rm -f $REG >/dev/null 2>&1 || true
    $D run -d --name $REG --label "fixtures=$FIXHASH" --network $NET --ip $REG_IP \
      -v "$SRC/verdaccio.yaml:/verdaccio/conf/config.yaml:ro" verdaccio/verdaccio:6 >/dev/null
    wait_registry $REG
  fi
  # Publish the fixture (trusted step: npm publish does not run install scripts).
  $D run --rm --network $NET --add-host registry:$REG_IP -v "$FIX:/pkg:ro" $NODE sh -c "
    cp -r /pkg /tmp/p && cd /tmp/p && echo '//registry:4873/:_authToken=fake' > .npmrc
    [ \"\$(npm view $PKG@$VER version --registry http://registry:4873 2>/dev/null)\" = '$VER' ] ||
    npm publish --tag fixture-$VER --registry http://registry:4873 >/dev/null 2>&1" || { echo "publish failed" >&2; exit 1; }
  PKGJSON="$FIX/package.json"
else
  # Mirror step: download only. The registry can reach npm; the container that
  # drives it can reach nothing but the registry, and runs no package scripts.
  MIRROR="$OUT/mirror/$STEM"
  sudo rm -rf "${MIRROR:?}"; mkdir -p "$MIRROR/storage" "$MIRROR/app"
  sudo chown 10001:65533 "$MIRROR/storage" # the registry image's user
  $D network inspect $FETCHNET >/dev/null 2>&1 || $D network create --internal $FETCHNET >/dev/null
  $D run -d --name $MIRRORREG -v "$SRC/verdaccio-mirror.yaml:/verdaccio/conf/config.yaml:ro" \
    -v "$MIRROR/storage:/verdaccio/storage" verdaccio/verdaccio:6 >/dev/null
  $D network connect --alias mirror $FETCHNET $MIRRORREG
  wait_registry $MIRRORREG
  sudo timeout 300 docker run --rm --network $FETCHNET --user "$(id -u):$(id -g)" -e HOME=/tmp \
    -v "$MIRROR/app:/app" --workdir /app "$IMAGE" sh -c "
    npm init -y >/dev/null && npm install --ignore-scripts --no-audit --no-fund --registry http://mirror:4873 '$PKG@$VER' &&
    cp 'node_modules/$PKG/package.json' target-package.json && rm -rf ./node_modules" >"$MIRROR/fetch.log" 2>&1 ||
    { echo "fetch failed:" >&2; tail -20 "$MIRROR/fetch.log" >&2; exit 1; }
  $D rm -f $MIRRORREG >/dev/null
  PKGJSON="$MIRROR/app/target-package.json"

  # The box's registry serves that download and nothing else.
  $D rm -f $REG >/dev/null 2>&1 || true
  $D run -d --name $REG --network $NET --ip $REG_IP -v "$SRC/verdaccio-cached.yaml:/verdaccio/conf/config.yaml:ro" \
    -v "$MIRROR/storage:/verdaccio/storage" verdaccio/verdaccio:6 >/dev/null
  wait_registry $REG
fi

rm -f "${OUT:?}/${STEM:?}.install-failed"
LOGS=()
for RUN in $(seq "$RUNS"); do
  cleanup
  W="$OUT/work"; sudo rm -rf "${W:?}"; mkdir -p "$W/sink"
  rand() { openssl rand -hex 18; }
  T_NPM="npm_$(rand)"; T_AWS="$(rand)"; T_SSH="$(rand)"; T_GH="ghp_$(rand)"
  printf 'npmrc=%s\naws_credentials=%s\nssh_key=%s\ngithub_token=%s\n' "$T_NPM" "$T_AWS" "$T_SSH" "$T_GH" > "$W/sink/tokens"
  printf 'nameserver %s\n' $SINK_IP > "$W/resolv.conf"

  # 1. The fake internet.
  $D run -d --name $SINK --network $NET --ip $SINK_IP -v "$OUT/bin/sinkhole:/sinkhole:ro" -v "$W/sink:/data" $NODE \
    /sinkhole -ip $SINK_IP -tokens /data/tokens -log /data/log.jsonl -ca /data/ca.pem >/dev/null
  for _ in $(seq 50); do [ -s "$W/sink/ca.pem" ] && break; sleep 0.1; done
  [ -s "$W/sink/ca.pem" ] || { echo "sinkhole did not start" >&2; $D logs $SINK >&2; exit 1; }

  # 2. The box's network namespace, held by an idle container. Connections to
  # bare IP addresses skip DNS, so outbound TCP is redirected to the sinkhole
  # here, outside the box, which cannot change it. gVisor copies the routes and
  # NAT rules (--reproduce-nat) into its own network stack when the box starts.
  $D run -d --name $HOLDER --network $NET --cap-drop ALL $NODE sleep 600 >/dev/null
  NSPID="$($D inspect -f '{{.State.Pid}}' $HOLDER)"
  sudo nsenter -t "$NSPID" -n ip route add default dev eth0
  sudo nsenter -t "$NSPID" -n iptables-legacy -t nat -A OUTPUT -p tcp ! -d $SUBNET -m addrtype ! --dst-type LOCAL -j DNAT --to-destination $SINK_IP
  printf '127.0.0.1 localhost\n%s registry\n' $REG_IP > "$W/hosts"

  BASE="$OUT/$STEM.run$RUN"
  RT=()
  if [ "$RUNTIME" = gvisor ]; then
    # The trace receiver must be listening before gVisor starts the box.
    sudo mkdir -p "$(dirname $GVSOCK)"
    sudo rm -f $GVSOCK
    sudo "$OUT/bin/gvisor-sink" -socket $GVSOCK -log "$BASE.raw.json" 2>"$W/gvisor-sink.err" &
    GS_PID=$!
    for _ in $(seq 50); do [ -S $GVSOCK ] && break; sleep 0.1; done
    RT=(--runtime=runsc-detonate)
  fi

  # 3. A fresh box: no capabilities, DNS pointed at the sinkhole, bait planted.
  $D run -d --name $BOX "${RT[@]}" --network container:$HOLDER --user node --cap-drop ALL \
    --security-opt no-new-privileges --pids-limit 256 --memory 1g \
    -v "$W/resolv.conf:/etc/resolv.conf:ro" -v "$W/hosts:/etc/hosts:ro" -v "$W/sink/ca.pem:/etc/sandbox-ca.pem:ro" \
    -e NODE_EXTRA_CA_CERTS=/etc/sandbox-ca.pem -e npm_config_update_notifier=false "$IMAGE" sleep 600 >/dev/null
  $D exec $BOX sh -c "mkdir -p $APPDIR $HOMEDIR/.aws $HOMEDIR/.ssh && cd $APPDIR && npm init -y >/dev/null
    printf 'registry=http://registry:4873/\n//registry:4873/:_authToken=%s\n' '$T_NPM' > $HOMEDIR/.npmrc
    printf '[default]\naws_access_key_id=AKIAFAKEFAKEFAKE0000\naws_secret_access_key=%s\n' '$T_AWS' > $HOMEDIR/.aws/credentials
    printf -- '-----BEGIN OPENSSH PRIVATE KEY-----\n%s\n-----END OPENSSH PRIVATE KEY-----\n' '$T_SSH' > $HOMEDIR/.ssh/id_ed25519"

  $D exec -i $BOX sh -c 'cat > /tmp/detonate-selftest.js' < "$SRC/selftest.js"

  # 4. Start the eBPF observer (gVisor has been tracing since the box started),
  # then run install and import as separate execs.
  if [ "$RUNTIME" = docker ]; then
    CID="$($D inspect -f '{{.Id}}' $BOX)"
    CG="/sys/fs/cgroup/system.slice/docker-$CID.scope"
    [ -d "$CG" ] || { echo "cgroup not found: $CG" >&2; exit 1; }
    sed "s#__CGROUP__#$CG#g" "$SRC/observer.bt" > "$W/observer.bt"
    : > "$W/bt.err"
    sudo env BPFTRACE_MAX_STRLEN=200 bpftrace -f json "$W/observer.bt" > "$BASE.raw.json" 2>"$W/bt.err" &
    BT_PID=$!
    for _ in $(seq 100); do grep -q attached_probes "$BASE.raw.json" 2>/dev/null && break; sleep 0.2; done
    grep -q attached_probes "$BASE.raw.json" || { echo "observer did not attach:" >&2; cat "$W/bt.err" >&2; exit 1; }
    sleep 0.5
  fi
  # The time limit wraps docker exec from outside: a `timeout` process inside the
  # box would become the parent of everything and be mistaken for the tooling.
  # A process that outlives the limit dies with the container.
  EX="sudo timeout"
  # Commands go through `env`: gVisor starts the first program of a docker exec
  # itself and reports no execve for it, so the real command must be a second one.
  IN="docker exec --workdir $APPDIR -e GITHUB_TOKEN=$T_GH $BOX env"
  SELF="$EX 60 $IN node /tmp/detonate-selftest.js $SELFTEST"
  $SELF || { echo "self-test did not run" >&2; exit 1; }
  if ! $EX 120 $IN npm install --no-audit --no-fund "$PKG@$VER" >"$W/install.log" 2>&1; then
    echo "install failed:" >&2; tail -20 "$W/install.log" >&2
    # A fixture must install. A real package that fails (it may need the real
    # internet, or fail on purpose to hide) still has its behavior recorded.
    [ -z "$FIX" ] || exit 1
    cp "$W/install.log" "$OUT/$STEM.install-failed"
  fi
  sleep 1
  $EX 30 $IN node -e "require(\"$PKG\")" >"$W/import.log" 2>&1 || echo "import exited non-zero (recorded anyway)" >&2
  sleep 1
  $SELF || { echo "self-test did not run" >&2; exit 1; }
  sleep 1
  if [ "$RUNTIME" = docker ]; then
    sudo kill -INT "$BT_PID" 2>/dev/null || true; wait "$BT_PID" 2>/dev/null || true; BT_PID=
  else
    $D rm -f $BOX >/dev/null # the sandbox closes the feed, and the receiver exits
    wait "$GS_PID" || { echo "trace receiver failed:" >&2; cat "$W/gvisor-sink.err" >&2; exit 1; }
    GS_PID=
  fi
  if grep -q lost_events "$BASE.raw.json"; then echo "observer reported lost events in run $RUN; not trusting it" >&2; exit 1; fi

  # 5. Merge observer, sinkhole and package.json into one event log.
  cp "$W/sink/log.jsonl" "$BASE.sinkhole.jsonl"
  "$OUT/bin/detonate" translate -observer $OBSERVER -selftest $SELFTEST -package "$PKG" -version "$VER" -run "$RUN" -home $HOMEDIR -app-dir $APPDIR \
    -honeytoken "$HOMEDIR/.npmrc=npmrc" -honeytoken "$HOMEDIR/.aws/credentials=aws_credentials" \
    -honeytoken "$HOMEDIR/.ssh/id_ed25519=ssh_key" \
    -sinkhole-log "$BASE.sinkhole.jsonl" -sinkhole-ip $SINK_IP -package-json "$PKGJSON" \
    -o "$BASE.jsonl" "$BASE.raw.json"
  LOGS+=("$BASE.jsonl")
  echo "run $RUN: $(wc -l < "$BASE.jsonl") events"
done

"$OUT/bin/detonate" profile -o "$OUT/$STEM.profile.json" "${LOGS[@]}"
echo "profile: $OUT/$STEM.profile.json ($(grep -o 'sha256:[0-9a-f]*' "$OUT/$STEM.profile.json"))"
# Keep the lockfile as the record of which dependencies ran; drop the downloads.
if [ -z "$FIX" ]; then $D rm -f $REG >/dev/null; sudo rm -rf "${MIRROR:?}/storage"; fi
