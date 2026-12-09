# Detonate: design brief

> Design decisions, methodology and milestone plan. For an overview of the project start at the [README](../README.md); live status is in [`PROGRESS.md`](../PROGRESS.md).
> Status: building, milestone by milestone, each one only after the owner approves it. Live status is in `PROGRESS.md`.

---

## 0. How to work on this project (read before doing anything)

1. **Teach before building.** The owner's goal is to understand this end to end well enough to explain it to recruiters and interviewers. Understanding matters more than the outcome. Explain each component and why it exists before proposing code.
2. **Build only an approved milestone.** Before each milestone, explain its components and get the owner's go-ahead; then build it. Do what you can yourself and leave only what you cannot do to the owner.
3. **New topic = new boards.** When a new topic is explained, add artboards to the design canvas (see section 14) as well as explaining it in chat.
4. **Flag weak or unverified claims.** Examples already flagged: "Miasma" and "ChainDrop" statistics from the original pitch are unverified; the exact number of host syscalls gVisor allows is uncertain (say "a few dozen" and check gVisor's docs before quoting a number); whether GitHub-hosted runners can run gVisor is unverified.
5. **Never put real malware, real secrets or real credentials** in the repo, in chat, or on the owner's Mac.

## 1. One-paragraph summary

Detonate watches new releases of npm and PyPI packages, installs and imports each one in an isolated sandbox, records what it actually does (processes started, files opened, network connections), compares that against the same package's previous versions, and gives a deterministic risk score with human-readable reasons. An optional LLM may write a plain-English summary, but **detection is never LLM-based**.

The core idea is **differential dynamic analysis: each package is its own baseline.** A package that always downloads a binary at install (esbuild) or compiles code (node-gyp) is not suspicious. A package that *starts* doing something new is. That cuts the noise that makes most single-version scanners unusable.

## 2. Scope decisions (made by the owner)

| Decision | Detail |
|---|---|
| Distribution | Open-source public GitHub repo on the owner's account |
| Cost | Low. No always-on service |
| Live service | **None.** No automatic scanning of feeds |
| Cloud VM | Used only temporarily to learn, build and run the backtest, then turned off. GCP preferred (likely credits, nested virtualization) |
| Centerpiece | A reproducible **backtest** with honest numbers, plus fake-malicious fixtures that run in CI |
| Purpose | Resume and learning project, not a product |

Cloud notes: use `e2-standard-2` (Spot is roughly $15 to 20 a month), not the free `e2-micro`. Set budget alerts. Put no real credentials on the VM. AWS Lambda cannot host detonation (no isolation control, time limits); serverless would only suit a watcher, differ or API, which are out of scope here.

## 3. Threat model and prior art

**In scope:** a *compromised popular package*, such as a stolen maintainer token or a poisoned CI pipeline that publishes a malicious new version of a legitimate package. Examples to cite: Shai-Hulud, Ultralytics (Dec 2024, with valid provenance).

**Out of scope:** typosquatting and brand-new malicious packages. They have no earlier version, so there is nothing to diff.

**Prior art to know and mention honestly:**
- OpenSSF Package Analysis (`ossf/package-analysis`): dynamic analysis, uses gVisor.
- Datadog GuardDog: static analysis rules.
- Datadog's malicious-software-packages dataset: a source of samples (mostly new malicious packages, see section 10 pitfalls).

Differentiator: the per-package differential baseline, deterministic explainable scoring, and honest evaluation.

## 4. System overview

```
new version -> mirror deps -> sandbox (install, import) -> trace events
  -> normalize -> behavior profile -> stable set (N runs)
  -> diff vs previous versions -> score -> verdict + report
```

Pipeline stages: fetch package and dependencies into a local mirror, detonate in an isolated sandbox with honeytokens, collect raw events, normalize into a feature set, compare against the baseline, apply weighted rules, output a score with reasons.

## 5. Sandbox design

### Concepts to be able to explain
- **Kernel and syscalls:** programs ask the kernel for everything (open file, connect, exec) through system calls. Watching syscalls is how you see behavior.
- **Containers (Docker, runc):** namespaces, cgroups, seccomp and capabilities restrict a process, but all containers share the host kernel. A kernel bug or misconfiguration is an escape path, which is why plain Docker is weak against deliberate malware.
- **gVisor:** a user-space kernel written in Go. Its runtime is `runsc`. The **Sentry** implements syscalls in user space (with its own network stack), so the package talks to the Sentry, not the host kernel. The **Gofer** is the only process that opens host files. The Sentry itself makes only a small set of host syscalls (**a few dozen; verify the exact number before quoting**). Platforms: `systrap` is the default; KVM needs nested virtualization.
- **eBPF, Falco, Tetragon:** eBPF lets you run small safe programs in the kernel to observe events. Falco and Tetragon are tools built on it. **Firecracker** is a microVM option with its own guest kernel.

### Telemetry options (decision pending, recommendation below)

| Option | Isolation | How you observe | Verdict |
|---|---|---|---|
| A. gVisor + its own trace feed read by Falco | Strong (user-space kernel) | Sentry trace events | **Recommended** |
| B. Plain Docker/runc + eBPF (Tetragon or Falco) on a throwaway VM | Weaker, but the VM is disposable | Host eBPF sees real syscalls | Simple **fallback** |
| C. Firecracker microVM + eBPF in the guest | Strongest | eBPF inside the guest | Later, if time allows |

The conflict to remember: host eBPF under gVisor sees only the Sentry, not the package, so with gVisor you must read gVisor's own trace feed instead.

### Network design
- Pre-fetch the package and all dependencies into a **local mirror** (Verdaccio for npm), then install **offline**. Any network attempt during install is then a signal, not noise.
- A **DNS sinkhole** captures the domains the package tries to resolve (the domain is the intent).
- Optionally a logging proxy or fake internet answers requests so the package keeps running and reveals its behavior.

### Honeytokens
Plant fake `~/.npmrc`, `~/.aws/credentials`, `GITHUB_TOKEN`, ssh keys, with **unique values per run**. Touching a token file is a syscall the sandbox sees. **Reading an environment variable is not a syscall**, so you cannot see it directly; instead you detect the token value **leaving in an outbound request** (logging proxy scans bodies) or reads of `/proc/<pid>/environ`.

### Phases and guardrails
- Phases: **install** and **import** (optionally a usage call). PyPI wheels do not execute at install, but sdists (`setup.py`) do.
- Guardrails: timeouts, cgroup CPU and memory limits, a **fresh sandbox per run**, a realistic environment against sandbox-aware malware.
- Known limitation: sleep evasion (waiting longer than the time limit).

## 6. Behavior profile format

One JSON document per package version.

**Five top-level parts:** metadata (name, version, tarball hash, pinned dependency tree, tool versions, schema version), static facts (lifecycle scripts, wheel vs sdist, native addons), install phase, import phase, canary events.
**Each phase holds three families:** processes (binary names and parent chain, never PIDs), files (category plus templated path), network (domain and port).
**Every feature also carries:** `id` (the normalized string the diff compares), `origin` (the package itself or which dependency), `evidence` (pointer to the raw event).

Features are plain strings, for example:
```
exec:node
file.read:credential:~/.npmrc
net.dns:evil.example
lifecycle:postinstall
```

### Normalization rules (raw event to feature)
1. **Template paths** (`<PKG>`, `~`).
2. **Collapse random names** (`<RAND>`).
3. **Categorize files** (credential, ssh_key, browser_data, tmp, package_own).
4. **Presence, not counts.**
5. **Sort and dedupe** so identical behavior gives byte-identical JSON and the same hash.
6. **Trim arguments** (keep binary and argument shape; raw line goes to evidence).

Example: `openat /home/sandbox/.npmrc` becomes `file.read:credential:~/.npmrc`.

### Noise handling
- **Stable set:** run each version N times (for example 3) and keep the **intersection**. Behavior in only some runs is the **flaky set**, ignored or weighted low. Cost is N times the compute.
- **Baseline:** use the **union of the last K versions**, not only the previous one. Example: a telemetry host skipped once in v2.0 would look "new" in v2.1 against previous-only (false alarm) but not against the union of three.
- Limit: behavior counts only if it triggers. Date- or CI-gated payloads and call-only payloads are missed.

## 7. Diff and scoring

**Diff = set subtraction:** `features(vN) minus features(vN-1 baseline)`.
- **Added** (in the new version only): scored. This is where all risk lives.
- **Removed:** noted in the report, no points.
- **Unchanged:** no signal.

**Scoring = weighted rules** (starting points, tuned on the backtest):

| Rule | Points |
|---|---|
| New lifecycle script | +20 |
| New process run at install (curl, sh) | +15 |
| New domain contacted | +25 |
| Credential file read | +40 |
| Persistence write (shell rc, cron, ssh key) | +30 |
| **Honeytoken touched or leaked** | **jumps straight to 100** |

Points add up and are **capped at 100**.
Worked example: `lifecycle:postinstall` (+20), `net.dns:evil.example` (+25), `file.read:credential:~/.npmrc` (+40) = 85, a Flag.

**Verdict thresholds (illustrative, tune on backtest):** Pass 0 to 29, Review 30 to 69, Flag 70 to 100.

**Why deterministic matters:** every point traces to an added feature, a rule and a pointer to the raw event, so it is explainable. A prompt-injected README can fool an LLM judge but cannot change a set subtraction.

### False-positive controls
Stable sets; union baseline; allowlist (registry hosts, known toolchain downloads weigh little or nothing); origin split (behavior from a new dependency is reported apart from the package itself); category scaling (a new tmp write is worth nothing, a new ssh key read is worth a lot); every point has a reason in the report.

## 8. Backtest methodology (the centerpiece)

Run releases with known answers through the **same code as the real tool**, then count.

- **Caught** (malicious, flagged), **Missed** (malicious, not flagged), **False alarm** (benign, flagged), **Correctly quiet** (benign, not flagged).
- **Recall** = caught / all malicious. Report as a count ("7 of 9"), never a bare percent.
- **False-positive rate** = false alarms / all benign. Report **per 1,000 releases**.
- **Threshold** is the one dial: low line = many false alarms, high line = missed attacks. Show a curve and defend the chosen point.
- **Base-rate trap:** attacks are rare, so a small false-positive rate is expensive (illustrative: 1% of 10,000 releases is about 100 false alarms against a handful of real attacks).

### Pitfalls to avoid
- **Tuning on the test set.** Tune weights on one split, report only on a held-out split.
- **Typosquats have no baseline.** Most public malware samples are new packages with nothing to diff. Use compromised releases, or inject known behavior into real versions and **label them synthetic**.
- **Hindsight lead time.** Say "would have flagged", not "did flag". Compare against when the release was publicly reported.
- **Cherry-picked benign set.** Choose benign packages before looking at results and include noisy ones (esbuild, node-gyp users).

### Safe handling of real samples
Disposable cloud VM with **nothing mounted**; only honeytokens in the environment; **never commit samples** (names and hashes only); offline or sinkholed network.

### Sentence for interviews
"On N known compromised releases it flagged k, and on M benign releases it raised f false alarms per 1,000, with weights tuned on a separate split. Here are the ones it missed and why."

## 9. Fake-malicious fixtures and CI

A **fixture** is a harmless package that copies attack behavior, delivered as a **pair of versions** (v1 clean, v2 adds the behavior) with a stored expected result. Fixtures use planted fake secrets, reserved `.example` domains and a local sink server.

| Fixture | Behavior | Expected |
|---|---|---|
| `benign-noisy` | Downloads a binary at install, in both versions | Pass, 0 |
| `postinstall-print` | v2 adds a postinstall that only prints | Pass, 20 |
| `curl-sinkhole` | v2 runs curl against a sinkholed `.example` domain | Review, 40 |
| `reads-fake-npmrc` | Reads the planted honeytoken `~/.npmrc` | Flag, 100 |
| `leaks-token` | Sends the planted token to a local sink server | Flag, 100 |
| `sleeps-first` | Waits ten minutes, then acts | **Known miss** (documented limitation) |

**CI loop (GitHub Actions) on every push:** build sandbox image, run each fixture pair, compare with the expected file (golden profile, score range, verdict), fail the build if a verdict changes. Because expectations live in the repo, behavior changes are visible in PR diffs.

**Test layers, cheapest to most expensive:**
1. Unit tests: normalize, diff, score as pure functions (seconds, every push).
2. Golden profile tests: saved raw event logs give the expected features (no sandbox).
3. Fixture end to end: through the real sandbox, in CI.
4. Backtest: real malware, disposable VM, run by hand; commit the results report, never the samples.

**Open question to verify early:** can GitHub-hosted runners run gVisor? If not, CI uses the plain Docker fallback and the gVisor path is tested on the VM.

**Current state (2026-12-07):** the fixtures run locally (`sandbox/check-fixtures.sh`), not in GitHub Actions. On the hosted runner (kernel 7.0) the bpftrace observer silently lost events. Revisit at M5.

## 10. Development workflow and safety

- **Never run untrusted code on the owner's Mac.** Mounting the project folder into a VM is fine for fake fixtures, but real malware is only ever handled on a separate disposable GCP VM with nothing mounted.
- Local dev: a Linux VM (OrbStack or Lima) with only the project folder mounted; fake-malicious fixtures; GitHub Actions CI.
- Backtest: separate GCP VM, created for the run, deleted after.
- Claude Code edits files on the Mac side of the mount; the VM runs them. The mount is the bridge, so keep it to the project folder and treat the VM as hostile for real samples.

## 11. Decisions still open

**Decided:** implementation language is **Go** (2026-12-06).


- Telemetry option: A (recommended), B (fallback), or C later.
- Exact feature naming scheme and credential-path list.
- Final weights and thresholds (to be tuned on the backtest).
- N (runs per version) and K (baseline window).
- Whether CI can run gVisor.
- Which compromised releases and benign packages make the backtest set.
- Whether to add Python (PyPI) in v1 or start with npm only.

## 12. What remains to discuss

1. Optional: add profile, diff and backtest terms to the Glossary board.
2. Owner answers the remaining open decisions in section 11 as the milestones need them (see `PROGRESS.md`).

(README, results and demo presentation has been covered, see section 12b.)

## 12b. Presenting the project (README, results, demo)

**README order:** (1) pitch and threat model with what is out of scope, (2) demo recording and a sample report, (3) one how-it-works diagram, (4) results, (5) limitations, (6) reproduce commands. A reader decides in about ten seconds.

**Results page:** a table with separate rows for real compromised releases and synthetic injected ones (never blended), as counts ("k of N") plus false alarms per 1,000 benign releases. Also publish the missed list with reasons, a threshold curve, the method and train/held-out split, and the sample size with why it is small. A limitations section is a strength.

**Ninety-second demo (fixtures only, no real malware on screen):** (1) `benign-noisy` gives Pass, (2) `reads-fake-npmrc` gives Flag 100, (3) open the report to show each point has a feature, a rule and evidence, (4) `sleeps-first` as the known miss and why, (5) the backtest summary. Formats: terminal recording in the README, a committed sample JSON report, an optional walkthrough clip.

## 12c. Build plan and milestones

**Progress is tracked in [`PROGRESS.md`](PROGRESS.md).** Nothing is built until the owner approves each milestone. Order rationale: do the cheap, pure, easy-to-understand logic first (it is where most bugs live and needs no sandbox), use the simple Docker option as the fallback before attempting gVisor, and handle real samples last.

Size is a rough guess (S small, M medium, L large), not a schedule.

| M | Name | Build | Done when | Explain-it question | Size |
|---|---|---|---|---|---|
| M0 | Setup and safety | Linux VM (OrbStack or Lima) with only the project folder mounted, repo, empty CI, GCP budget alert | A trivial script runs in the VM from the repo; nothing else mounted | Why must real malware never go through the mount? | S |
| M1 | Pure core | Profile schema, normalize, diff, score as pure functions; unit tests; hand-written golden raw-event logs | All unit and golden tests pass with no sandbox | Walk one raw event through to a feature and to points | M |
| M2 | Minimal sandbox | Option B: Docker plus an eBPF observer on the VM; local npm mirror (Verdaccio); install one fixture offline; save raw events | Raw events for one fixture appear in a file | What can this observer see, and what can it not? | L |
| M3 | Canaries and stability | Honeytokens, DNS sinkhole, logging proxy, install and import phases, N runs with intersection, union baseline | Token touch and token leak detected; stable set identical across reruns | Why is an env var read invisible, and how do you catch it? | L |
| M4 | Fixtures and CI | Six fixture pairs with expected files, GitHub Actions | CI fails when a verdict changes; all six match | Why keep a known-miss fixture? | M |
| M5 | gVisor path | Swap runtime to gVisor, read its trace feed, compare profiles with M2 | Same fixtures give the same verdicts, or the differences are explained | Why gVisor over Docker, and what did it cost? | L |
| M6 | Backtest | Assemble sets, hold-out split, run on a disposable GCP VM, write the report | Results report committed: counts, missed list, threshold curve | What does "k of N" mean, and what does it not mean? | L |
| M7 | Polish | README, demo recording, limitations, optional LLM summary | A stranger can clone the repo and reproduce the fixtures | Give the 60-second pitch | S |

**Working rules:** (1) before each milestone, Claude explains the components involved and the owner approves; (2) a milestone is finished only when its explain-it question is answered without notes; (3) npm only until M4 passes, add PyPI afterward if time allows; (4) **language: Go** (owner's decision, 2026-12-06; Python was the alternative suggested for iteration speed; the owner's reason was not stated). Sandbox, eBPF and container pieces are configuration and shell in either language. Use Go's standard `testing` package with table-driven tests and `testdata/` golden files for M1.

### M0 notes
- Two places run code: the **local Linux VM** (fake fixtures only) and, at M6, a **disposable cloud VM** (real samples, nothing mounted, deleted after). The Mac never runs untrusted code.
- **Check VM sharing defaults.** OrbStack and Lima may share more than the project folder (possibly your whole home directory) by default. Verify and restrict this before running anything. This is unverified here; read each tool's current docs.
- Set a cloud **budget alert before creating any cloud VM**.
- Smoke test: a trivial Go program builds and runs inside the VM.

### M1 notes (decisions made while building, 2026-12-06)
Code: `internal/event` (raw log format), `internal/normalize`, `internal/profile`, `internal/diff`, `internal/score`, `internal/analyze` (wiring, report, golden tests), `cmd/detonate` (CLI). These refine sections 6 and 7:
- **Raw event log:** JSON Lines, line 1 a `meta` record (package, version, run, home, app dir, honeytoken paths), then `exec`, `open`, `dns`, `connect`, `lifecycle`, `canary_leak` events. Parsed strictly (unknown fields fail). M2 and M5 translate their observers into this format.
- **Feature identity is phase + origin + id.** Origin must be part of it: npm itself reads `~/.npmrc`, and that must not hide the package reading it.
- **Origin:** a process started inside `node_modules/<name>` belongs to that package (`self` or `dep:<name>`); children inherit; anything else in the install phase is `tool` (npm, never scored); in the import phase it is `self`. Limitation: during import, behavior of dependencies loaded by `require` is attributed to `self`.
- **Noise:** system-library reads are dropped; activity inside the package's own folder, `node_modules`, the app dir, tmp and caches collapses to the category (`file.write:tmp`). System writes are kept but carry no points yet.
- **Processes:** the feature is the binary name only (`exec:curl`). Not yet distinguished: `node -e <code>` versus `node script.js`.
- **Script runners** (`sh`, `bash`, `node`, `npm`, ...) score 0: they are how any lifecycle script runs and the lifecycle rule already counted it. What the script then does is scored.
- **One point per new host**, whether seen as DNS, connect or both; a new port on a known host is not new.
- **Honeytokens:** `canary.touch` jumps to 100 when added; `canary.leak` is absolute (flags even if the baseline leaked too, or the leak is flaky).
- **Lifecycle features are the script name**, so a changed script command is not itself a feature; its behavior is.
- **Removed** is reported against the most recent baseline only; **added** is against the union of all baselines (stable and flaky).

### M2 notes (decisions made while building, 2026-12-06)
Code: `sandbox/` (observer, runner, registry config), `internal/observe` (translator), `fixtures/` (fake packages).
- **Runtime:** plain Docker inside the Lima VM (Option B), fake fixtures only; gVisor replaces it in M5. The install container sits on a Docker `--internal` network whose only other member is the Verdaccio registry, so there is no route out. It runs as a non-root user with all capabilities dropped, no-new-privileges, a pid limit and a memory limit.
- **Observer:** bpftrace tracepoints (execve enter and exit, openat, connect, sched_process_fork) filtered to the container's cgroup. The box starts idle, the observer attaches, then the work runs via `docker exec`, so nothing is missed.
- **Failed execs are dropped** using the exit status: shells try every PATH entry and most attempts fail.
- **Phases:** the harness runs `node -e require("<pkg>")` for the import phase; the translator starts that phase at that exec.
- **Parent pids** come from fork events because bpftrace 0.20.2 aborts on `task_struct`. Working directory is therefore not captured directly: the observer reads `npm_package_json` from the exec environment, and the translator uses its directory as the exec cwd so normalize attributes lifecycle behavior to the package. Descendants inherit through ppid; a re-parented process (daemon, double fork) would be attributed to `tool`.

### M3 notes (decisions made while building, 2026-12-07)
- **Fake internet:** the box's `resolv.conf` points at the sinkhole, which answers every A query with itself and serves HTTP and HTTPS with a per-run CA (`NODE_EXTRA_CA_CERTS`). The registry is reached through `/etc/hosts` and is not proxied.
- **Bare IPs:** a default route plus a DNAT rule inside the box's network namespace (the box has no capabilities to change them) sends other outbound TCP to the sinkhole. The network stays `--internal`.
- **Merging:** sinkhole records carry CLOCK_MONOTONIC, the clock eBPF uses, and are slotted among the observed events; the process is taken from the latest connect to the same port.
- **Phases:** install and import are separate `docker exec` calls with the time limit outside the box, so neither inherits the harness as a parent.

### M5 notes (decisions made while building, 2026-12-07)
- **Our own reader instead of Falco:** `cmd/gvisor-sink` accepts gVisor's remote trace sink (SOCK_SEQPACKET, 8 byte header, protobuf) and `internal/gvisor` decodes the four messages used: execve (successful only), clone, openat, connect.
- **Fail closed:** gVisor only logs a warning for a bad trace config and runs untraced, and reports dropped messages in each header. The self-test and the dropped count both fail the run.
- **First exec is invisible:** the harness runs commands through `env` so the real command is a traced execve.
- **Network:** an idle container owns the namespace with the default route and DNAT rule; gVisor copies them (`--reproduce-nat`). The network is still `--internal`.
- **Cost:** a second setup path, a hand-maintained decoder tied to gVisor's proto field numbers, and no `open` or `openat2` tracing beyond `openat`.

### M6 notes (step 1, 2026-12-09)
- **Two stages:** download with scripts off into a per-version Verdaccio store, then install offline from that store alone. The store is deleted afterwards; the lockfile stays.
- **Failed installs are evidence, not errors:** a package could exit non-zero after doing something, so the behavior is kept and the row says `install_failed`.
- **Harmless real packages run in the local VM** (owner approved 2026-12-09); known malware still never does.

## 13. Interview cheat sheet

- **Why differential?** Each package is its own baseline, so legitimately scary install behavior does not trigger alerts.
- **Why not static analysis only?** Obfuscated or downloaded payloads hide from static scans; dynamic behavior shows what actually happens. (Static facts are still recorded.)
- **Why gVisor over Docker?** A shared kernel is weak against deliberate malware; gVisor interposes a user-space kernel.
- **Why not an LLM for detection?** Non-deterministic, injectable, unexplainable. Rules are reproducible and auditable. An LLM may only summarize.
- **How do you see env var reads?** You cannot (not a syscall); you catch the token leaving in a request.
- **What does it miss?** Time- or CI-gated payloads, sleep evasion, call-only payloads, an attacker who mimics behavior the package already had.
- **How did you evaluate?** Backtest on known compromised releases and benign releases, held-out split, recall as counts, false positives per 1,000, missed list published.
- **Where do the weights come from?** Starting guesses tuned on a training split, validated on a held-out split.

## 14. Design canvas (diagrams)

Boards live in [`design/boards/`](design/boards/) as `.dc.html` files with `canvas.json` as the index. They are **Design-type artifact files**: they render in the Claude artifact viewer, not as standalone pages in a browser.

Published artifact (private to the owner): https://claude.ai/artifact/DSfGNm6Bw5UBkcd4Aqpydv

| # | File | Topic |
|---|---|---|
| 1 | `Main.dc.html` | Pipeline overview |
| 2 | `Sandbox.dc.html` | Sandbox architecture |
| 3 | `Syscalls.dc.html` | Docker vs gVisor syscall path |
| 4 | `Telemetry.dc.html` | Telemetry options A, B, C |
| 5 | `Glossary.dc.html` | Twelve key terms |
| 6 | `Normalize.dc.html` | Raw events to features |
| 7 | `Anatomy.dc.html` | Anatomy of a profile |
| 8 | `Stability.dc.html` | Stable sets and baselines |
| 9 | `Visibility.dc.html` | What the sandbox can and cannot see |
| 10 | `Diff.dc.html` | Diffing two profiles |
| 11 | `Scoring.dc.html` | Weighted scoring, worked example |
| 12 | `Verdict.dc.html` | Verdicts and false-positive controls |
| 13 | `Pipeline.dc.html` | Backtest pipeline |
| 14 | `Metrics.dc.html` | Metrics, thresholds, base-rate trap |
| 15 | `Pitfalls.dc.html` | Safe handling and pitfalls |
| 16 | `Fixtures.dc.html` | Fake-malicious fixtures |
| 17 | `CI.dc.html` | The CI loop |
| 18 | `Layers.dc.html` | The test layers |
| 19 | `ReadmeStructure.dc.html` | README sections in order |
| 20 | `ResultsPage.dc.html` | Presenting results |
| 21 | `DemoFlow.dc.html` | The ninety-second demo |
| 22 | `Milestones.dc.html` | Build milestones |
| 23 | `M0.dc.html` | M0 setup and safety |

**Style (so new boards match):** IBM Plex Sans and Mono; ink `#14202B`, muted `#34465A`, ground `#F5F7F9`; card kinds `neutral`, `bad`, `iso`, `obs`, `bait`, `good`. Diagrams are built from absolute-positioned cards, one `<svg>` per straight arrow segment, unique `dc-arrow-head-filled-N` marker ids, arrow tips 1px short of the target edge.

Generator scripts are in [`design/generators/`](design/generators/): `gen.py` defines the `Board` helper and boards 1 to 5, `gen2.py` adds boards 6 to 9, `gen3.py` to `gen8.py` add boards 10 to 23 (`gen7.py` and `gen8.py` add the milestones and M0 boards) and append to `canvas.json`. They are reference material; `gen2.py` expects a `canvas-current.json` (the five-board index) that is not kept here, so to add boards, copy the pattern in `gen5.py`.

**Not verified:** the boards were never screenshotted or rendered during creation, so layout and arrow alignment are unchecked. Open the artifact and report any board that looks off.

## 15. Folder layout

```
Detonate/
  README.md              project overview
  docs/DESIGN.md         design brief (this file)
  PROGRESS.md            progress tracker (status, checklist, session log)
  CLAUDE.md              instructions loaded by Claude sessions
  go.mod                 Go module
  cmd/detonate/          CLI: build profiles from logs, compare versions
  cmd/smoke/             M0 smoke program
  internal/              event, normalize, profile, diff, score, analyze (M1 pure core)
  vm/                    Lima VM config, create and isolation-check scripts
  .github/workflows/     CI
  design/
    boards/              .dc.html boards and canvas.json
    generators/          Python scripts that produced the boards
```

## 16. Glossary (short)

- **Syscall:** a request from a program to the kernel.
- **Sentry / Gofer / runsc:** gVisor's user-space kernel, its file-access helper, and its runtime.
- **eBPF:** safe small programs run in the kernel to observe events.
- **Honeytoken / canary:** a fake secret planted to detect misuse.
- **Feature:** one normalized behavior string.
- **Profile:** the set of features for one package version.
- **Stable set / flaky set:** features in every run vs some runs.
- **Baseline:** earlier versions the new one is compared against.
- **Recall / false-positive rate:** share of attacks caught / share of benign releases wrongly flagged.
