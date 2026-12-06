import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

# Board 10: diff
b = Board(1440, 920, 'Diffing Two Profiles')
b.header('Diffing two profiles',
         'The diff is plain set subtraction on feature strings. Only what is new in this version carries risk.',
         [('neutral', 'Inputs and operation'), ('bad', 'New behavior'), ('good', 'No signal')])
b.band(64, 188, 1312, 440, label='v2.1 MINUS v2.0')
b.text(96, 230, 380, 'v2.0 STABLE SET', size=12, weight=500, color=MUTED, mono=True)
b.text(96, 430, 380, 'v2.1 STABLE SET (CANDIDATE)', size=12, weight=500, color=MUTED, mono=True)
b.raw(96, 252, 380, 150, 'exec:node<br>exec:sh<br>net.connect:registry.npmjs.org:443', 'neutral', size=12.5)
b.raw(96, 452, 380, 150, 'exec:node<br>exec:sh<br>net.connect:registry.npmjs.org:443<br>lifecycle:postinstall<br>file.read:credential:~/.npmrc<br>net.dns:evil.example', 'neutral', size=12.5)
b._seg(476, 327, 518, 327, False)
b._seg(476, 527, 518, 527, False)
b._seg(518, 327, 518, 527, False)
b.arrow(518, 430, 560, 430, 'From both stable sets to the subtraction step')
b.card(560, 380, 240, 100, 'Set subtraction', 'Per feature id, new minus old', 'neutral', strong=True)
b._seg(800, 430, 820, 430, False)
b._seg(820, 290, 820, 542, False)
for cy, n in [(290, 'Added'), (416, 'Removed'), (542, 'Unchanged')]:
    b.arrow(820, cy, 840, cy, f'From the subtraction step to {n}')
b.card(840, 240, 500, 100, 'Added: in v2.1 only', 'lifecycle:postinstall, file.read:credential:~/.npmrc, net.dns:evil.example. These get scored.', 'bad')
b.card(840, 366, 500, 100, 'Removed: in v2.0 only', 'Dropped behavior. Usually harmless, noted in the report.', 'neutral')
b.card(840, 492, 500, 100, 'Unchanged: in both', 'Same as before. No signal, so no points.', 'good')
b.band(64, 668, 1312, 216, label='WHY EACH BUCKET IS TREATED THIS WAY')
for i, (t, s, k) in enumerate([
    ('Added is the signal', 'A compromised release adds behavior. Everything dangerous shows up here.', 'bad'),
    ('Removed is weak', 'Code that stops doing something rarely hurts. A lot disappearing can hint at a rewrite.', 'neutral'),
    ('Only the change counts', 'A package that always downloads a binary is not scary. A package that starts to is.', 'good')]):
    b.card(96 + i * 424, 724, 400, 128, t, s, k)
b.save('Diff.dc.html')

# Board 11: scoring
b = Board(1440, 1012, 'Scoring the Diff')
b.header('Scoring the diff',
         'Each added feature matches a rule with a weight. The weights add up to a 0 to 100 score.',
         [('obs', 'Weighted rule'), ('bait', 'Honeytoken override'), ('bad', 'Points earned'), ('neutral', 'Total and verdict')])
b.band(64, 188, 1312, 230, label='RULES AND WEIGHTS (STARTING POINTS, TUNED ON THE BACKTEST)')
rules = [
    ('+20 Lifecycle script', 'New postinstall or install script', 'obs'),
    ('+15 New process', 'New binary run during install, such as curl or sh', 'obs'),
    ('+25 New domain', 'Contact with a domain never seen before', 'obs'),
    ('+40 Credential read', 'Reads an npmrc, cloud keys or ssh keys', 'obs'),
    ('+30 Persistence write', 'Writes a shell rc, cron entry or ssh key', 'obs'),
    ('= 100 Honeytoken', 'A fake secret was touched or leaked', 'bait'),
]
for i, (t, s, k) in enumerate(rules):
    b.card(96 + i * 212, 244, 188, 150, t, s, k)
b.band(64, 458, 1312, 340, label='WORKED EXAMPLE')
ex = [('lifecycle:postinstall', '+20', 'Lifecycle script'), ('net.dns:evil.example', '+25', 'New domain'), ('file.read:credential:~/.npmrc', '+40', 'Credential read')]
for i, (f, p, r) in enumerate(ex):
    top = 520 + i * 80
    cy = top + 32
    b.raw(96, top, 420, 64, f, 'neutral', size=13)
    b.arrow(516, cy, 640, cy, f'From {f} to its rule, {r}', 'matches')
    b.card(640, top, 200, 64, p, r, 'bad')
    b._seg(840, cy, 880, cy, False)
b._seg(880, 552, 880, 712, False)
b.arrow(880, 632, 920, 632, 'From the three scores to the total')
b.card(920, 582, 200, 100, 'Total', '20 + 25 + 40 = 85', 'neutral', strong=True)
b.arrow(1120, 632, 1160, 632, 'From the total to the verdict')
b.card(1160, 582, 180, 100, 'Flag', '85 is above the 70 line', 'bad', strong=True)
b.band(64, 838, 1312, 140, label='CAP AND OVERRIDE')
b.card(96, 886, 600, 72, 'Cap at 100', 'Points add up but never pass 100', 'neutral')
b.card(720, 886, 620, 72, 'Honeytoken override', 'A touched canary jumps to 100, whatever else was seen', 'bait')
b.save('Scoring.dc.html')

# Board 12: verdict + false positives
b = Board(1440, 1012, 'Verdicts and False Positives')
b.header('From score to verdict, and keeping false alarms low',
         'Thresholds turn the score into an action. Several design choices keep benign releases below the line.',
         [('good', 'Pass'), ('bait', 'Review'), ('bad', 'Flag'), ('obs', 'Noise control')])
b.band(64, 188, 1312, 250, label='SCORE TO VERDICT')
for i, (t, s, k) in enumerate([('Pass: 0 to 29', 'Nothing worth a human look', 'good'), ('Review: 30 to 69', 'Worth reading the report', 'bait'), ('Flag: 70 to 100', 'Treat as suspect and investigate', 'bad')]):
    b.card(96 + i * 424, 252, 400, 110, t, s, k, strong=True)
b.text(96, 386, 1240, 'Cut-offs are tuned on the backtest so benign releases stay under the review line while known-bad ones land above it.', size=13, color=MUTED, lh=19)
b.band(64, 478, 1312, 480, label='FALSE-POSITIVE CONTROLS')
fp = [('Stable sets', 'Flaky behavior never enters the diff', 'neutral'),
      ('Union baseline', 'Compare against the last few versions, not one', 'neutral'),
      ('Allowlist', 'Registry hosts and known toolchain downloads weigh little or nothing', 'obs'),
      ('Origin split', 'Behavior from a new dependency is reported apart from the package itself', 'obs'),
      ('Category scaling', 'A new tmp write is worth nothing, a new ssh key read is worth a lot', 'obs')]
pos = [(96, 534, 400), (520, 534, 400), (944, 534, 400), (96, 696, 616), (736, 696, 608)]
for (x, y, w), (t, s, k) in zip(pos, fp):
    b.card(x, y, w, 130, t, s, k)
b.card(96, 858, 1248, 72, 'Every point has a reason', 'The report lists each added feature, the rule that fired and a pointer to the raw event. That is what makes it explainable.', 'good')
b.save('Verdict.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
new = {
    'Diff.dc.html': {"x": 0, "y": 6436, "w": 1440, "h": 920, "title": "10 · Diffing two profiles"},
    'Scoring.dc.html': {"x": 1520, "y": 6436, "w": 1440, "h": 1012, "title": "11 · Scoring the diff"},
    'Verdict.dc.html': {"x": 0, "y": 7568, "w": 1440, "h": 1012, "title": "12 · Verdicts and false positives"},
}
for k, v in new.items():
    canvas['boards'][k] = v
    if k not in canvas['order']:
        canvas['order'].append(k)
canvas['notes']['t3'] = {"x": 0, "y": 6176, "text": "Diff and scoring", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok3', OUT)
