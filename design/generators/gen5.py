import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

# Board 16: fixtures
b = Board(1440, 940, 'Fake-Malicious Fixtures')
b.header('Fake-malicious fixtures',
         'Harmless packages that copy the behavior of attacks, each with a known correct verdict.',
         [('neutral', 'Fixture package'), ('obs', 'What it does'), ('good', 'Expected: pass'), ('bait', 'Expected: review or known miss'), ('bad', 'Expected: flag')])
b.band(64, 188, 1312, 700, label='SIX FIXTURES, EACH WITH AN EXPECTED RESULT')
b.text(96, 234, 280, 'FIXTURE', size=12, weight=500, color=MUTED, mono=True)
b.text(420, 234, 280, 'BEHAVIOR AND FEATURES', size=12, weight=500, color=MUTED, mono=True)
b.text(1020, 234, 280, 'EXPECTED RESULT', size=12, weight=500, color=MUTED, mono=True)
rows = [
    ('benign-noisy', 'Downloads a binary at install', 'Same in both versions, so no diff', 'Pass: 0', 'good', 'Nothing new, nothing scored'),
    ('postinstall-print', 'v2 adds a postinstall that only prints text', 'lifecycle:postinstall', 'Pass: 20', 'good', 'Under the review line'),
    ('curl-sinkhole', 'v2 runs curl against a sinkholed .example domain', 'exec:curl, net.dns:fixture.example', 'Review: 40', 'bait', '15 + 25 added together'),
    ('reads-fake-npmrc', 'Reads the planted honeytoken ~/.npmrc', 'file.read:credential:~/.npmrc', 'Flag: 100', 'bad', 'Honeytoken override'),
    ('leaks-token', 'Sends the planted token to a local sink server', 'token value found in request body', 'Flag: 100', 'bad', 'Honeytoken leaked out'),
    ('sleeps-first', 'Waits ten minutes, then acts', 'Nothing seen inside the time limit', 'Known miss', 'bait', 'A documented limitation'),
]
for i, (name, beh, feat, exp, kind, why) in enumerate(rows):
    top = 268 + i * 100
    cy = top + 38
    b.raw(96, top, 280, 76, name, 'neutral', size=13, weight=500)
    b.arrow(376, cy, 420, cy, f'From fixture {name} to its behavior')
    b.card(420, top, 560, 76, beh, feat, 'obs')
    b.arrow(980, cy, 1020, cy, f'From the behavior of {name} to its expected result')
    b.card(1020, top, 320, 76, exp, why, kind)
b.save('Fixtures.dc.html')

# Board 17: CI loop
b = Board(1440, 900, 'The CI Loop')
b.header('The CI loop',
         'Every push builds the sandbox, runs each fixture pair, and fails the build if a verdict changes.',
         [('neutral', 'Step'), ('iso', 'Sandbox'), ('obs', 'Tool run'), ('good', 'Outcome')])
b.band(64, 188, 1312, 260, label='ON EVERY PUSH')
steps = [('Push', 'Code lands on GitHub', 'neutral'),
         ('Build sandbox', 'Container image and runtime', 'iso'),
         ('Run each pair', 'Detonate v1 and v2 of every fixture', 'obs'),
         ('Compare', 'Result against the expected file', 'neutral'),
         ('Pass or fail', 'A changed verdict fails the build', 'good')]
for i, (t, s, k) in enumerate(steps):
    b.card(96 + i * 268, 252, 200, 110, t, s, k)
    if i < 4:
        b.arrow(296 + i * 268, 307, 364 + i * 268, 307, f'From {t} to {steps[i+1][0]}')
b.band(64, 488, 1312, 400, label='WHAT EACH FIXTURE CONTAINS')
b.card(96, 552, 400, 140, 'A pair of versions', 'v1 is clean and v2 adds the behavior, so the diff has a real baseline.', 'neutral')
b.card(520, 552, 400, 140, 'An expected result file', 'The golden profile, the score range and the verdict, saved in the repo.', 'neutral')
b.card(944, 552, 400, 140, 'Assertions', 'Features match, score is in range, verdict matches. Any change shows up in the diff of the PR.', 'good')
b.card(96, 732, 1248, 110, 'No real malware and no real hosts', 'Fixtures use planted fake secrets, reserved .example domains and a local sink server. Anyone can clone the repo and run them safely.', 'iso')
b.save('CI.dc.html')

# Board 18: test layers
b = Board(1440, 900, 'The Test Layers')
b.header('The four test layers',
         'Cheap, fast tests catch most mistakes. The expensive tests run rarely.',
         [('good', 'Runs on every push'), ('obs', 'Needs the sandbox'), ('iso', 'Manual, on a disposable VM')])
b.band(64, 188, 1312, 650, label='FROM CHEAPEST TO MOST EXPENSIVE')
layers = [
    ('Unit tests', 'Normalize, diff and score as plain functions', 'Seconds, on a laptop or in CI, every push.', 'good'),
    ('Golden profile tests', 'Saved raw event logs must give the expected features', 'No sandbox needed, so it is fast and exact. Catches normalization regressions.', 'good'),
    ('Fixture end to end', 'Fake-malicious packages through the real sandbox', 'Minutes, in CI. Whether the runner can use gVisor is something to verify early.', 'obs'),
    ('Backtest', 'Real malware and many benign releases', 'Run by hand on a disposable cloud VM. The results report is committed, never the samples.', 'iso'),
]
for i, (t, s, d, k) in enumerate(layers):
    top = 252 + i * 134
    b.card(96, top, 400, 110, t, s, k)
    b.card(520, top, 820, 110, 'Where it runs and how often', d, k)
b.text(96, 796, 1240, 'Most of the logic is pure functions, so most bugs are caught in seconds without a sandbox.', size=13, color=MUTED, lh=19)
b.save('Layers.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
new = {
    'Fixtures.dc.html': {"x": 0, "y": 11620, "w": 1440, "h": 940, "title": "16 · Fake-malicious fixtures"},
    'CI.dc.html': {"x": 1520, "y": 11620, "w": 1440, "h": 900, "title": "17 · The CI loop"},
    'Layers.dc.html': {"x": 0, "y": 12680, "w": 1440, "h": 900, "title": "18 · The test layers"},
}
for k, v in new.items():
    canvas['boards'][k] = v
    if k not in canvas['order']:
        canvas['order'].append(k)
canvas['notes']['t5'] = {"x": 0, "y": 11360, "text": "Fixtures and CI", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok5')
