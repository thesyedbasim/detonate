# Detonate progress tracker

> **Single source of truth for where the project stands.** A new session reads this file, then `docs/DESIGN.md` (the design brief).
> Update this file at the end of every working session: milestone status, the current milestone's checklist, the session log, and open items.

**Last updated:** 2026-12-09
**Current milestone:** M5 gVisor path (built; owner item open: explain-it question)
**Repo:** https://github.com/thesyedbasim/detonate (public)
**Also open:** M0 owner items (GCP question, M0 explain-it question)
**Next milestone:** M6 Backtest (step 1 of 4 built; owner approves each next step; the local-or-cloud VM decision is needed before real malware)

---

## 1. What this project is (30 seconds)

Detonate installs a new npm (later PyPI) release in a sandbox, records what it does (processes, files, network), diffs that against the package's previous versions, and gives a deterministic, explainable risk score. Each package is its own baseline. Open-source resume and learning project: no live service, a backtest on known compromised releases is the centerpiece. Full design: `docs/DESIGN.md`.

## 2. How we work (rules that carry across sessions)

1. **Teach before building.** Before each milestone Claude explains the components involved; the owner approves; then Claude builds.
2. A milestone is **done** only when its "Done when" check passes **and** the owner answers its explain-it question without notes.
3. Claude does what it can itself and leaves only what it cannot do (accounts, billing, publishing decisions) to the owner.
4. Ask before anything public or outward-facing (creating the GitHub repo, pushing, cloud resources).
5. Never run untrusted code on the Mac. Fake fixtures run only in the local VM; real samples only on a disposable cloud VM with nothing mounted (M6).
6. Language: **Go**. npm only until M4 passes.

## 3. Milestones

Status values: `not started`, `in progress`, `built` (works, owner items open), `done`.

| M | Name | Status | Done when | Explain-it question |
|---|---|---|---|---|
| M0 | Setup and safety | **built** | A trivial program runs in the VM from the repo; nothing else mounted | Why must real malware never go through the mount? |
| M1 | Pure core | **built** | Profile schema, normalize, diff, score as pure Go functions; all unit and golden tests pass with no sandbox | Walk one raw event through to a feature and to points |
| M2 | Minimal sandbox | **built** | Docker plus eBPF observer in the VM, local npm mirror (Verdaccio), one fixture installed offline; raw events saved to a file | What can this observer see, and what can it not? |
| M3 | Canaries and stability | **built** | Honeytokens, DNS sinkhole, logging proxy, install and import phases, N runs with intersection; token touch and leak detected; stable set identical across reruns | Why is an env var read invisible, and how do you catch it? |
| M4 | Fixtures | **built** | Six fixture pairs with expected files; a local run fails when a verdict changes | Why keep a known-miss fixture? |
| M5 | gVisor path | **built** | Same fixtures under gVisor give the same verdicts, or differences are explained | Why gVisor over Docker, and what did it cost? |
| M6 | Backtest | **in progress** | Results report committed: counts, missed list, threshold curve (disposable GCP VM) | What does "k of N" mean, and what does it not mean? |
| M7 | Polish | not started | A stranger can clone the repo and reproduce the fixtures; demo recorded | Give the 60-second pitch |

Detail per milestone: `docs/DESIGN.md` section 12c.

## 4. Current milestone: M0 checklist

- [x] Linux VM created with Lima (`detonate`, Ubuntu 24.04, vz, 4 CPU / 4 GiB / 30 GiB)
- [x] Only the repo is mounted, **read-only**, at `/detonate` (Lima's default `~` mount deliberately not inherited)
- [x] SSH agent forwarding off; no container runtime yet
- [x] Isolation check script passes (`vm/check-isolation.sh`)
- [x] Go 1.27.4 installed in the VM (checksum verified in provisioning)
- [x] Smoke program `cmd/smoke` builds, tests and runs in the VM
- [x] CI workflow (`.github/workflows/ci.yml`: vet, test, smoke); first run green on GitHub
- [x] Local git repo, first commit
- [x] Public GitHub repo `thesyedbasim/detonate` created and pushed (owner approved 2026-12-06)
- [x] License: MIT (owner's choice, 2026-12-06), `LICENSE` added
- [ ] **Owner:** GCP budget alert. The account gcloud is currently logged in with has only a **closed** billing account. Use the account with credits, Billing > Budgets & alerts, alerts at 50/90/100%. Must exist before any cloud VM.
- [ ] **Owner:** answer the explain-it question without notes

## 4b. M1 checklist (pure core)

- [x] Raw event log format and strict parser (`internal/event`)
- [x] Normalize: origins, path templating, random-name collapse, file categories, noise rules (`internal/normalize`)
- [x] Profile: feature identity, stable/flaky across N runs, behavior hash, canonical JSON (`internal/profile`)
- [x] Diff against the union of baseline versions (`internal/diff`)
- [x] Score: weighted rules with reasons and evidence, honeytoken override, thresholds (`internal/score`)
- [x] Report and CLI: `detonate profile`, `detonate compare` (`internal/analyze`, `cmd/detonate`)
- [x] Unit tests (table-driven) for every stage
- [x] Nine golden cases with hand-written logs and hand-decided verdicts: the six planned fixtures plus `dep-curl`, `union-baseline`, `stable-set` (`internal/analyze/testdata/cases`)
- [x] All tests pass in the VM and on the Mac; CI adds a gofmt check
- [ ] **Owner:** review the decisions in docs/DESIGN.md "M1 notes" (they refine sections 6 and 7)
- [ ] **Owner:** answer "Walk one raw event through to a feature and to points" without notes

## 4c. M2 checklist (minimal sandbox)

Historical: M4 later replaced the fixtures named in 4c and 4d (now `fixtures/<name>/<version>`) and `check-m3.sh` (now `check-fixtures.sh`).

- [x] Docker (29.1, systemd cgroups) installed in the Lima VM; `node:22-slim` and `verdaccio/verdaccio:6` pulled
- [x] Offline registry: Verdaccio on a Docker `--internal` network (no route out), no uplinks (`sandbox/verdaccio.yaml`)
- [x] Fake fixture `fixtures/color-utils-1.0.1` (postinstall reads `~/.npmrc` and tries to reach 203.0.113.9)
- [x] eBPF observer: bpftrace script filtered to the container's cgroup (`sandbox/observer.bt`): execve (with exit status), openat, connect, fork
- [x] Translator `internal/observe` + `detonate translate`, unit-tested; raw bpftrace JSON becomes the M1 event log
- [x] One command runs it all: `bash sandbox/run-fixture.sh fixtures/color-utils-1.0.1 1` (in the VM); output in the VM at `~/detonate-out/`, a copy in `runs/` (gitignored)
- [x] Done check: ~3,450 real events in a file; `detonate profile` accepts it; isolation check still passes
- [ ] **Owner:** answer "What can this observer see, and what can it not?" without notes
- [x] **Origin gap fixed:** the observer reads `npm_package_json` from the exec environment (bpftrace 0.20.2 cannot read cwd), the translator sets the exec cwd to that package dir, and normalize now attributes the postinstall's `net.connect:203.0.113.9:80`, `file.read:credential:~/.npmrc` and `exec:node` to origin `self`. Limit: only lifecycle scripts carry the variable; descendants inherit through ppid, so a process re-parented away (double fork, daemon) would fall back to `tool`.

Observer limits found while building (record for the explain-it answer):
- Sees syscalls only: execve, openat, connect, fork. No env-var reads, no DNS names (only the IP asked of 127.0.0.11:53), no payloads.
- Relative paths in `openat` stay relative (no per-process cwd); IPv6 connects are not recorded yet; argv is cut at 8 entries and at the first empty entry; some argv strings read empty when the page is not resident (e.g. `sh -c ...` from npm).
- Real installs are noisy: 3,440 opens for one tiny package; the system-library noise rule drops most of them.

## 4d. M3 checklist (canaries and stability)

- [x] Honeytokens with unique values per run: `.npmrc`, `.aws/credentials`, ssh key, `GITHUB_TOKEN` env var
- [x] DNS sinkhole and logging HTTP/HTTPS proxy (`cmd/sinkhole`, `internal/sinkhole`); scans plain, base64, hex and URL-encoded values; per-run CA
- [x] Bare-IP connections redirected to the sinkhole inside the box's network namespace
- [x] Lifecycle scripts recorded from `package.json`
- [x] Three fresh-container runs per version; profile is the stable set
- [x] Done check `bash sandbox/check-m3.sh` (in the VM) passes: token touch (color-utils 1.0.1) and token leak (http-helpers 0.9.1) flagged; stable set identical on rerun
- [x] Fixed an M2 bug: import-phase behavior was attributed to `tool` (harness shell was the parent), so it was never scored
- [ ] **Owner:** answer "Why is an env var read invisible, and how do you catch it?" without notes

Limits: encrypted or chunked tokens are not found; clients that ignore `NODE_EXTRA_CA_CERTS` fail TLS (name still logged); only TCP is redirected for bare IPs; the sinkhole record's process is inferred from the latest connect to that port; the sinkhole always answers 200 with an empty body, so payloads needing a real second stage stop there.

## 4e. M4 checklist (fixtures)

- [x] Six fixture pairs in `fixtures/<name>/{1.0.0,1.0.1}` with `expect.json`
- [x] Box image with curl (`sandbox/Dockerfile`)
- [x] Observer self-test (`sandbox/selftest.js`): 100 execs, opens and connects before and after the work; the run fails if any is missing, if lost events are reported, or if the install or import command is not seen
- [x] `bash sandbox/check-fixtures.sh` (in the VM): all six match, twice in a row
- [x] Observer `#include` lines removed (from the CI probe); the probe branch is deleted
- [ ] Not in CI by decision (see open decisions); run the check after any sandbox, normalize or score change
- [ ] **Owner:** answer "Why keep a known-miss fixture?" without notes

Limit of the self-test: it catches steady loss, not an occasional dropped event during the install itself.

## 4f. M5 checklist (gVisor)

- [x] `runsc` release-20261130.0 from gVisor's apt repository; one-time setup is `bash sandbox/setup-vm.sh` (in the VM)
- [x] Trace feed receiver `cmd/gvisor-sink` and hand-written decoder `internal/gvisor` (no protobuf dependency)
- [x] `observe.TranslateGVisor` shares the sinkhole merge, phases and self-test with the eBPF path
- [x] Box network held by an idle container; bare-IP redirect copied into gVisor with `--reproduce-nat` (verified with a temporary fixture; no permanent fixture covers it)
- [x] gVisor is the default; `DETONATE_RUNTIME=docker` keeps the eBPF path
- [x] All six fixtures give the same verdicts on both; gVisor profiles identical across reruns
- [ ] **Owner:** answer "Why gVisor over Docker, and what did it cost?" without notes
- [ ] Not tried: whether gVisor tracing works on a GitHub runner

Differences between the two paths (all in tooling, none affect a score): eBPF sees the harness's `env` wrapper; eBPF reports some relative opens as bare fd-like numbers (`file.read:other:<N>`); npm's `sh -c` is attributed to the package under gVisor (it has the real cwd) and to the tool under eBPF.

## 4g. Results dashboard (added 2026-12-09, outside the M0 to M7 plan; owner approved)

- [x] `detonate site -in DIR -o OUT` writes static pages from `*.report.json`, profiles and run logs (`internal/site`)
- [x] Package text is escaped and pages forbid scripts; golden-page and hostile-input tests
- [x] `vm/dashboard.sh` (on the Mac) builds in the VM and copies the pages to `runs/site` (gitignored)
- [x] Checked in a browser with the six fixtures, desktop and phone width

Limits: only compared releases get a row; reports are the `<name>.report.json` files `check-fixtures.sh` writes, so a report left over from an earlier run still shows.

## 4h. M6 step 1: real packages (approved 2026-12-09)

M6 steps: (1) run real packages, (2) fix the release list and split before seeing results, (3) run real samples on a disposable machine, (4) tune and report.

- [x] `run-fixture.sh NAME@VERSION`: mirror step downloads the package and dependencies with `--ignore-scripts` (the fetch container reaches only the mirror registry), then the box installs offline from that download; the box's registry takes no publishes; gVisor only
- [x] Scoped names (`@scope/name` is `@scope__name` in file names)
- [x] `sandbox/run-batch.sh LIST`: several baseline versions, a failure is recorded and the rest still run, summary in `~/detonate-real/batch.tsv`; a failed `npm install` is recorded as `install_failed`, not dropped
- [x] Box image has python3, make, g++ and local Node headers (native packages could not build without them)
- [x] `vm/dashboard.sh real` shows the results
- [x] Trial: six popular packages (`sandbox/trial-packages.txt`), all Pass 0. They were looked at while building, so keep them out of the held-out set.

Found, for steps 2 to 4:
- **Likely false positive:** a release that starts compiling native code adds `exec:cc`, `make`, `python3`, ... at +15 each. Seen with bufferutil by comparing in reverse. Decide the rule on the tuning split.
- Dependencies resolve to what npm serves today, not what it served when the release was published (the lockfile in `~/detonate-real/mirror/` records what ran). `npm install --before` may fix this; not tried.
- Time limits (install 120 s, import 30 s) are untested on large packages. Linux arm64 only here.
- `rm` lines in the scripts use `${VAR:?}` so an empty variable stops the script.
- Fixed: the registry readiness check pinged `localhost`, which Verdaccio does not answer on, so it silently waited out every retry.

Open: where the real samples run (recommendation: temporary GCP VM, because DESIGN section 0 forbids real malware on the Mac).

## 4i. Synthetic attack re-creations (added 2026-12-09, owner approved)

Harmless pairs in `fixtures/synthetic-*`, with verdicts predicted before the first run. All four predictions held on gVisor and eBPF. They are **synthetic**: never count them as real detections.

| Fixture | Result | What it shows |
|---|---|---|
| `synthetic-credential-theft` | Flag 100 | Flagged by the file opens. The leak was **not** seen: the tokens left inside one base64 bundle |
| `synthetic-second-stage` | Review 60 | Not a Flag; the fake internet returns an empty second script |
| `synthetic-persistence` | Review 50 | A write to `~/.bashrc` is not a Flag at these weights |
| `synthetic-ci-gated` | Pass 0 | Known miss: the box does not set `CI` |

For tuning: the scanner finds a token only when it is encoded on its own; setting `CI` in the box would expose CI-gated payloads. Inference, not tested: theft of an environment token sent in such a bundle would open no file, so it would not be flagged.

## 5. How to resume (commands)

```bash
limactl start detonate                                            # boot the VM
limactl shell --workdir /detonate detonate bash vm/check-isolation.sh   # verify isolation
limactl shell --workdir /detonate detonate bash -lc 'go test ./... && go run ./cmd/smoke'
limactl shell --workdir /detonate detonate bash -lc 'bash sandbox/check-fixtures.sh'   # all six fixture pairs, 3 runs each (a few minutes)
vm/dashboard.sh                                                   # after check-fixtures: result pages in runs/site/
limactl stop detonate                                             # when finished
```

Rebuild the VM from scratch: `limactl delete -f detonate && ./vm/create.sh` (first run downloads ~600 MB).
Golden files: after an intended rule change run `go test ./internal/analyze -update` **on the Mac** (Go 1.27.4 via Homebrew; the VM mount is read-only), then review the git diff of `testdata/` before committing.
Try the CLI: `go run ./cmd/detonate profile -o /tmp/old.json internal/analyze/testdata/cases/curl-sinkhole/1.0.0.run1.jsonl`, same for `1.0.1`, then `go run ./cmd/detonate compare -new /tmp/new.json -baseline /tmp/old.json`.
Edit code on the Mac; run it in the VM. The mount is read-only, so the VM cannot write into the repo; anything that must write (generated files, golden updates) runs on the Mac or writes inside the VM.

## 6. Repo map (what exists now)

| Path | What it is |
|---|---|
| `README.md` | Public project overview |
| `docs/DESIGN.md` | Design brief: decisions, sandbox, scoring, backtest, milestones (12c) |
| `PROGRESS.md` | This tracker |
| `LICENSE` | MIT |
| `CLAUDE.md` | Tells new Claude sessions to read this file first |
| `vm/detonate.yaml` | Lima VM config (single read-only mount, Go provisioning) |
| `vm/create.sh` | Creates and starts the VM with the repo path filled in, runs the isolation check |
| `vm/check-isolation.sh` | Runs inside the VM; fails if anything but `/detonate` is shared or if it is writable |
| `cmd/smoke/` | M0 smoke program and its test |
| `cmd/detonate/` | CLI: `profile` (logs to profile), `compare` (profiles to scored report; exit 1 on Flag) |
| `internal/event` | Raw event log format and strict parser |
| `internal/normalize` | Raw events to features |
| `internal/profile` | Features, profiles, stable/flaky sets |
| `internal/diff` | Set subtraction against the baseline union |
| `internal/score` | Weighted rules, reasons, verdicts |
| `internal/observe` | eBPF observer output to raw events (M2) |
| `cmd/gvisor-sink`, `internal/gvisor` | Receives and decodes gVisor's trace feed |
| `cmd/sinkhole`, `internal/sinkhole` | Fake internet: DNS, HTTP/HTTPS, token scanner |
| `sandbox/` | `observer.bt` (bpftrace), `setup-vm.sh`, `gvisor-session.json`, `run-fixture.sh`, `check-fixtures.sh`, `selftest.js`, `Dockerfile`, `verdaccio.yaml` |
| `fixtures/` | Fake packages that run in the sandbox |
| `internal/analyze` | Wiring, report rendering, golden tests and cases |
| `sandbox/run-batch.sh`, `sandbox/trial-packages.txt` | Batch run of real harmless packages |
| `internal/site`, `vm/dashboard.sh` | Static HTML result pages and the script that builds and copies them |
| `.github/workflows/ci.yml` | CI: go vet, go test, smoke run |
| `design/boards/` | 23 design boards (Design artifact: https://claude.ai/artifact/DSfGNm6Bw5UBkcd4Aqpydv) |

## 7. Open decisions (from docs/DESIGN.md section 11)

- **Decided (owner, 2026-12-07): the real sandbox is tested locally, not in GitHub CI, for now.** CI keeps running the Go tests, including the golden cases on saved logs, so a broken observer will not fail CI. Revisit at M5 (options: a pinned-kernel VM on the runner, a newer bpftrace, or gVisor's trace feed). M4's "Done when" becomes: all six fixture pairs match their expected verdicts in a local run.
- Telemetry option: A (recommended), B (fallback for M2), or C later
- Feature naming and credential-path list: first version decided in M1 (docs/DESIGN.md "M1 notes"); revisit after the backtest
- **GCP or local backtest VM** (asked 2026-12-06, not yet answered): proposal is a local disposable Lima VM with nothing mounted and no internet as the default, GCP optional; would drop the budget alert from M0
- Weights and thresholds (tuned on the backtest)
- N (runs per version) and K (baseline window)
- Whether CI can run gVisor (unverified)
- Backtest set: which compromised and benign releases

## 8. Session log (newest first)

- **2026-12-09** Added four synthetic attack re-creations (4i); all ten fixture pairs match on both paths. Real malware was not downloaded or run.
- **2026-12-09** M6 step 1 built (4h): real packages run offline under gVisor from a download-only mirror; six popular packages pass. Dashboard committed and pushed earlier the same day.
- **2026-12-09** Built the results dashboard (4g). Golden updates for it: `go test ./internal/site -update` on the Mac.
- **2026-12-09** Status review, no code changed. Re-ran from a copy inside the VM: Go tests pass; all six fixtures match on gVisor and eBPF. Found the VM still mounting the old `~/Documents` path; repointed it to the repo under `~/Code` (owner asked); isolation check, tests and fixtures pass from `/detonate`. No results dashboard or UI exists.
- **2026-12-07** M5 built: gVisor runtime and trace reader, default path; six fixtures match on gVisor and eBPF. Found: a bad trace config only warns and runs the box untraced (the self-test caught it); gVisor reports no execve for the first program of a docker exec.

- **2026-12-07** M4 built: six fixture pairs, observer self-test, local `check-fixtures.sh` (all match). Random binary names now collapse. Probe branch deleted.

- **2026-12-07** CI probe (branch `ci-sandbox-probe`): **the sandbox does not work on GitHub's `ubuntu-24.04` runner as is** (kernel 7.0 x86_64, bpftrace 0.20.2). (1) The observer's `#include` lines fail to compile there; removing them works locally and on the runner (fix is only on the branch). (2) The observer then silently loses many exec and open records (22 to 1,376 events across identical runs), with no lost_events notice; a package that should Flag passed. Cause unverified (suspect: bpftrace 0.20 with newer kernels' preemptible syscall tracepoints). M4 CI approach undecided.

- **2026-12-07** M3 built: sinkhole and logging proxy, per-run honeytokens, bare-IP redirect, lifecycle facts, three runs per version; `check-m3.sh` passes. Fixed import-phase attribution.

- **2026-12-06** M2 built: Docker in the VM, offline Verdaccio on an internal network, bpftrace observer, translator, one fixture run produces ~3,450 real events and `detonate profile` accepts them. Owner approved Docker for M2 on condition that gVisor follows in M5. Found: bpftrace 0.20.2 crashes on `task_struct` reads, so ppid comes from fork events and cwd is missing (origin gap, 4c). Origin gap then fixed (npm_package_json from the exec environment). Nothing committed yet.
- **2026-12-06** M1 built: raw event format, normalize, profile, diff, score, report, CLI; unit tests plus nine golden cases, all passing in the VM. Decisions recorded in docs/DESIGN.md "M1 notes". Go installed on the Mac (only for regenerating golden files). GCP-vs-local question still open.
- **2026-12-06** Added MIT license (owner's choice).
- **2026-12-06** Published: public repo https://github.com/thesyedbasim/detonate, first CI run green. Before pushing, removed the GCP project ID and absolute Mac paths (generator scripts now use paths relative to the repo) and folded those fixes into the unpushed commits so they never reached GitHub.
- **2026-12-06** M0 built. Lima VM `detonate` with a single read-only mount; isolation check and Go smoke test pass in the VM; CI workflow and `.gitignore` written; local git init with first commit. Found: Lima's stock Ubuntu template mounts the whole home folder, so the config avoids it. Found: the owner's separate Colima VM (used for Docker) likely mounts home too; never run fixtures there. Added this tracker and `CLAUDE.md`.
- **2026-12-06** Language decided: Go. Build plan M0 to M7 written (README 12c), M0 board added.
- **2026-12-04 to 12-06** Design and teaching phase: scope, sandbox, telemetry, profiles, diff and scoring, backtest, fixtures and CI, presentation; 23 design boards.
