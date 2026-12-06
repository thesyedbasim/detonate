# Detonate: instructions for Claude sessions

Start every session by reading, in order:
1. `PROGRESS.md`: current milestone, checklist, open owner items, session log.
2. `docs/DESIGN.md`: the design brief (section 0 for working rules, 12c for the milestone plan).

Working rules (short form; details in PROGRESS.md section 2):
- Teach before building: explain a milestone's components and get the owner's approval before writing its code.
- Do what you can yourself; leave only what you cannot do (accounts, billing, public publishing) to the owner. Ask before creating the GitHub repo, pushing, or creating cloud resources.
- Never run untrusted code on the Mac. Run code in the Lima VM `detonate` (repo mounted read-only at `/detonate`): `limactl shell --workdir /detonate detonate bash -lc '<cmd>'`.
- Go, standard `testing`, table-driven tests, `testdata/` golden files.
- Flag weak or unverified claims instead of repeating them.

At the end of a working session, update `PROGRESS.md`: milestone status table, current checklist, open items, and a new line at the top of the session log.
