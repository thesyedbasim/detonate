# Detonate

[![ci](https://github.com/thesyedbasim/detonate/actions/workflows/ci.yml/badge.svg)](https://github.com/thesyedbasim/detonate/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Differential dynamic analysis for package releases.** Detonate installs a new npm release in a sandbox, records what it does (processes, files, network), compares that with the same package's earlier versions, and produces a deterministic, explainable risk score.

> **Status: early development.** The analysis core and a local gVisor sandbox give the expected verdict on ten fake fixture pairs, two of them deliberate misses; four are synthetic re-creations of attack patterns. There is no backtest yet, so there are **no detection results to report**. See [Status](#status).

## Why

Supply-chain attacks often arrive as a routine-looking new release: a `postinstall` script that phones home, a read of `~/.npmrc`, a new binary downloaded at install time. Scanning a single version is noisy, because plenty of legitimate packages download binaries or compile code during install.

Detonate's idea is that **each package is its own baseline**. A package that has always fetched a binary at install is not suspicious for doing so again. A package that starts doing something it never did before is. Detection is a set difference between two behavior profiles, and every point of the score traces back to a rule and a raw event. No LLM is involved in detection.

## How it works

```
  package@new ──▶ sandbox ──▶ raw events ──▶ normalize ──▶ profile ──┐
                 (gVisor +     (exec, open,   (features,    (stable   │
                  trace feed)   connect)       noise out)    set of N  ├─▶ diff ──▶ score ──▶ report
                                                             runs)     │   (added vs        (reasons +
  package@old ──▶ same pipeline ───────────────────────────────────────┘    baseline)       evidence)
```

1. **Sandbox.** The package is installed from an offline local registry (Verdaccio) inside a [gVisor](https://gvisor.dev/) container with no route out. gVisor's trace feed records process launches, file opens and connection attempts. (A plain Docker path with an eBPF observer is kept for comparison.) A sinkhole plays the internet: it logs the domains asked for and scans what is sent for planted fake secrets.
2. **Normalize.** Raw events become stable features such as `exec:curl`, `file.read:credential:~/.npmrc` or `net.connect:203.0.113.9:80`. Random temp names collapse, system-library noise is dropped, and each feature is attributed to the package itself, one of its dependencies, or the tooling (npm).
3. **Profile.** A version's profile is the set of features present in every run, so flaky behavior is ignored.
4. **Diff and score.** Features added since the baseline versions are scored with simple weighted rules. Touching a planted fake credential (a honeytoken) is an automatic maximum. Verdicts are Pass, Review or Flag.

Example output, from the hand-written test case `reads-fake-npmrc` (a fake package whose new version reads a planted `~/.npmrc`):

```
env-config@3.2.1 vs 3.2.0
verdict: FLAG (score 100)

points:
  +100 honeytoken_touched   canary.touch:npmrc [install, self]  evidence 3.2.1.run1.jsonl#14
  +40  sensitive_file       file.read:credential:~/.npmrc [install, self]  evidence 3.2.1.run1.jsonl#14

13 unchanged features
```

## Status

Detonate is built milestone by milestone. Live status is tracked in [`PROGRESS.md`](PROGRESS.md).

| Milestone | What | State |
|---|---|---|
| M0 | Isolated Linux VM, CI for the analysis code | built |
| M1 | Pure analysis core (normalize, profile, diff, score) with golden tests | built |
| M2 | Minimal sandbox: Docker, offline registry, eBPF observer | built |
| M3 | Honeytokens, DNS sinkhole, logging proxy, repeated runs | built |
| M4 | Six fixture pairs with expected verdicts, observer self-test | built |
| M5 | gVisor runtime for stronger isolation | built |
| M6 | Backtest on known compromised and benign releases | not started |
| M7 | Polish, demo, results write-up | not started |

The centerpiece, once built, is a reproducible backtest with honest counts and a published list of misses.

## Limitations

- **npm only.** PyPI may follow once the npm path is solid.
- **The tracer sees syscalls, not intent.** It cannot see environment-variable reads or activity that stays inside one process. A sinkhole logs domain names and scans requests for planted fake tokens, which catches a stolen value when it leaves in plain, base64, hex or URL-encoded form, but not when it is encrypted or split.
- **No sandbox is perfect.** gVisor is a much stronger boundary than plain Docker, but not a guarantee. Only fake fixtures run locally, inside a disposable VM with a single read-only mount; real samples are reserved for a throwaway VM with nothing mounted (M6).
- **Evasion is possible.** Payloads gated on time, CI environments or a long sleep will be missed. One fixture (`sleeps-first`) documents this on purpose.
- **Weights and thresholds are untuned** starting values until the backtest exists.

## Try it

You need Go (version in [`go.mod`](go.mod)). The analysis core runs anywhere and needs no sandbox:

```bash
go test ./...

# Profile two versions of a test case, then compare them
C=internal/analyze/testdata/cases/reads-fake-npmrc
go run ./cmd/detonate profile -o /tmp/old.json $C/3.2.0.run1.jsonl
go run ./cmd/detonate profile -o /tmp/new.json $C/3.2.1.run1.jsonl
go run ./cmd/detonate compare -new /tmp/new.json -baseline /tmp/old.json
```

`compare` exits non-zero on a Flag, so it can gate a CI job.

The sandbox (M2) runs in a local [Lima](https://lima-vm.io/) VM that mounts only this repository, read-only. Setup, the run command and the isolation check are in [`PROGRESS.md`](PROGRESS.md#5-how-to-resume-commands). Run only the fake fixtures in [`fixtures/`](fixtures/); never run real malware on your own machine.

Install the sandbox in the VM once, then run the fixtures:

```bash
limactl shell --workdir /detonate detonate bash -lc 'bash sandbox/setup-vm.sh'
```

```bash
limactl shell --workdir /detonate detonate bash -lc 'bash sandbox/check-fixtures.sh'
```

To browse the results as web pages (each release's score, the reasons with their raw events, and what the package ran, opened and contacted), run this on the Mac after the fixture check, then open `runs/site/index.html`:

```bash
vm/dashboard.sh
```

Real packages can be run too. Each one is first downloaded with its dependencies, without running any scripts, and then installed offline under gVisor. This list holds a few popular, harmless ones. **Do not put known malware in it**; that needs a disposable machine.

```bash
limactl shell --workdir /detonate detonate bash -lc 'bash sandbox/run-batch.sh sandbox/trial-packages.txt'
```

**CI covers the analysis code only.** The sandbox and its fixtures are checked locally with the command above; the eBPF observer loses events on GitHub's newer kernel, and the gVisor path has not been tried there. Each sandbox run performs a self-test and fails if the tracer misses any of it.

## Repository layout

| Path | Contents |
|---|---|
| `cmd/detonate/` | CLI: `profile`, `compare`, `translate`, `site` |
| `internal/event` | Raw event log format and strict parser |
| `internal/observe` | eBPF observer and sinkhole output to raw events |
| `cmd/gvisor-sink`, `internal/gvisor` | gVisor trace receiver and decoder |
| `cmd/sinkhole`, `internal/sinkhole` | Fake DNS and web server with token scanner |
| `internal/normalize`, `profile`, `diff`, `score` | The analysis pipeline |
| `internal/analyze` | Wiring, report rendering, golden test cases |
| `internal/site` | Static HTML result pages |
| `sandbox/` | Setup, run and check scripts, tracer configs, offline registry config |
| `fixtures/` | Fake packages that run in the sandbox |
| `vm/` | Lima VM definition and isolation check |
| `docs/DESIGN.md` | Design brief: decisions, methodology, milestone plan |
| `design/` | Design boards (HTML) |

## Safety

Detonate's fixtures are harmless fakes. Nothing in this repository should contain real malware, real credentials or real tokens, and contributions that add any will be rejected. Real samples are out of scope for the repo and for local machines.

## License

[MIT](LICENSE)
