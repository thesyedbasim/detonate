# Detonate progress tracker

> **Single source of truth for where the project stands.** A new session reads this file, then `README.md` (the design brief).
> Update this file at the end of every working session: milestone status, the current milestone's checklist, the session log, and open items.

**Last updated:** 2026-12-06
**Current milestone:** M0 Setup and safety (built and verified; owner items open: GCP budget alert, explain-it question)
**Repo:** https://github.com/thesyedbasim/detonate (public)
**Next milestone:** M1 Pure core (not started; Claude explains its components first and the owner approves before any code)

---

## 1. What this project is (30 seconds)

Detonate installs a new npm (later PyPI) release in a sandbox, records what it does (processes, files, network), diffs that against the package's previous versions, and gives a deterministic, explainable risk score. Each package is its own baseline. Open-source resume and learning project: no live service, a backtest on known compromised releases is the centerpiece. Full design: `README.md`.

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
| M1 | Pure core | not started | Profile schema, normalize, diff, score as pure Go functions; all unit and golden tests pass with no sandbox | Walk one raw event through to a feature and to points |
| M2 | Minimal sandbox | not started | Docker plus eBPF observer in the VM, local npm mirror (Verdaccio), one fixture installed offline; raw events saved to a file | What can this observer see, and what can it not? |
| M3 | Canaries and stability | not started | Honeytokens, DNS sinkhole, logging proxy, install and import phases, N runs with intersection; token touch and leak detected; stable set identical across reruns | Why is an env var read invisible, and how do you catch it? |
| M4 | Fixtures and CI | not started | Six fixture pairs with expected files in GitHub Actions; CI fails when a verdict changes | Why keep a known-miss fixture? |
| M5 | gVisor path | not started | Same fixtures under gVisor give the same verdicts, or differences are explained | Why gVisor over Docker, and what did it cost? |
| M6 | Backtest | not started | Results report committed: counts, missed list, threshold curve (disposable GCP VM) | What does "k of N" mean, and what does it not mean? |
| M7 | Polish | not started | A stranger can clone the repo and reproduce the fixtures; demo recorded | Give the 60-second pitch |

Detail per milestone: `README.md` section 12c.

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

## 5. How to resume (commands)

```bash
limactl start detonate                                            # boot the VM
limactl shell --workdir /detonate detonate bash vm/check-isolation.sh   # verify isolation
limactl shell --workdir /detonate detonate bash -lc 'go test ./... && go run ./cmd/smoke'
limactl stop detonate                                             # when finished
```

Rebuild the VM from scratch: `limactl delete -f detonate && ./vm/create.sh` (first run downloads ~600 MB).
Edit code on the Mac; run it in the VM. The mount is read-only, so the VM cannot write into the repo; anything that must write (generated files, golden updates) runs on the Mac or writes inside the VM.

## 6. Repo map (what exists now)

| Path | What it is |
|---|---|
| `README.md` | Design brief: decisions, sandbox, scoring, backtest, milestones (12c) |
| `PROGRESS.md` | This tracker |
| `LICENSE` | MIT |
| `CLAUDE.md` | Tells new Claude sessions to read this file first |
| `vm/detonate.yaml` | Lima VM config (single read-only mount, Go provisioning) |
| `vm/create.sh` | Creates and starts the VM with the repo path filled in, runs the isolation check |
| `vm/check-isolation.sh` | Runs inside the VM; fails if anything but `/detonate` is shared or if it is writable |
| `cmd/smoke/` | M0 smoke program and its test |
| `.github/workflows/ci.yml` | CI: go vet, go test, smoke run |
| `design/boards/` | 23 design boards (Design artifact: https://claude.ai/artifact/DSfGNm6Bw5UBkcd4Aqpydv) |

## 7. Open decisions (from README section 11)

- Telemetry option: A (recommended), B (fallback for M2), or C later
- Feature naming scheme and credential-path list (needed for M1)
- Weights and thresholds (tuned on the backtest)
- N (runs per version) and K (baseline window)
- Whether CI can run gVisor (unverified)
- Backtest set: which compromised and benign releases

## 8. Session log (newest first)

- **2026-12-06** Added MIT license (owner's choice).
- **2026-12-06** Published: public repo https://github.com/thesyedbasim/detonate, first CI run green. Before pushing, removed the GCP project ID and absolute Mac paths (generator scripts now use paths relative to the repo) and folded those fixes into the unpushed commits so they never reached GitHub.
- **2026-12-06** M0 built. Lima VM `detonate` with a single read-only mount; isolation check and Go smoke test pass in the VM; CI workflow and `.gitignore` written; local git init with first commit. Found: Lima's stock Ubuntu template mounts the whole home folder, so the config avoids it. Found: the owner's separate Colima VM (used for Docker) likely mounts home too; never run fixtures there. Added this tracker and `CLAUDE.md`.
- **2026-12-06** Language decided: Go. Build plan M0 to M7 written (README 12c), M0 board added.
- **2026-12-04 to 12-06** Design and teaching phase: scope, sandbox, telemetry, profiles, diff and scoring, backtest, fixtures and CI, presentation; 23 design boards.
