import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

b = Board(1440, 980, 'Build Milestones')
b.header('Build milestones',
         'Cheap and understandable first, risky and expensive last. Nothing starts until you approve it.',
         [('neutral', 'Setup or polish'), ('good', 'Pure logic'), ('obs', 'Sandbox work'), ('iso', 'Isolation upgrade'), ('bait', 'Handles real samples')])
b.band(64, 188, 1312, 520, label='EIGHT MILESTONES, READ LEFT TO RIGHT, THEN THE SECOND ROW')
ms = [
    ('M0 · Setup and safety', 'Linux VM, repo, budget alert. Done: a script runs in the VM.', 'neutral'),
    ('M1 · Pure core', 'Schema, normalize, diff, score, with golden tests. Done: tests pass, no sandbox.', 'good'),
    ('M2 · Minimal sandbox', 'Docker plus observer, offline mirror. Done: raw events for one fixture.', 'obs'),
    ('M3 · Canaries and stability', 'Honeytokens, sinkhole, N runs. Done: leak detected, stable set repeats.', 'obs'),
    ('M4 · Fixtures and CI', 'Six fixture pairs in CI. Done: all six match their expected verdicts.', 'obs'),
    ('M5 · gVisor path', 'Swap the runtime, compare profiles. Done: same verdicts or explained gaps.', 'iso'),
    ('M6 · Backtest', 'Sets, split, disposable VM. Done: results report committed.', 'bait'),
    ('M7 · Polish', 'README, demo, limitations. Done: a stranger can reproduce the fixtures.', 'neutral'),
]
for i, (t, s, k) in enumerate(ms):
    row, col = divmod(i, 4)
    x = 96 + col * 324
    y = 252 + row * 220
    b.card(x, y, 270, 190, t, s, k)
    if col < 3:
        b.arrow(x + 270, y + 95, x + 324, y + 95, f'From {t} to {ms[i+1][0]}')
b.band(64, 748, 1312, 190, label='THE RULE BETWEEN MILESTONES')
b.card(96, 804, 1248, 110, 'Explain-it check', 'Each milestone ends with one question you answer out loud without notes. If you cannot, stop and learn before building on it.', 'neutral')
b.save('Milestones.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
canvas['boards']['Milestones.dc.html'] = {"x": 0, "y": 16500, "w": 1440, "h": 980, "title": "22 · Build milestones"}
if 'Milestones.dc.html' not in canvas['order']:
    canvas['order'].append('Milestones.dc.html')
canvas['notes']['t7'] = {"x": 0, "y": 16240, "text": "Build plan", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok7')
