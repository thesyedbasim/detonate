import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

# Board 13: pipeline
b = Board(1440, 940, 'The Backtest Pipeline')
b.header('The backtest pipeline',
         'Run releases with known answers through the real tool, then count what it caught and what it got wrong.',
         [('bad', 'Known malicious'), ('good', 'Known benign'), ('obs', 'The tool itself'), ('neutral', 'Score and threshold')])
b.band(64, 188, 1312, 330, label='RUN BOTH SETS THROUGH THE SAME PIPELINE')
b.card(96, 252, 300, 110, 'Malicious set', 'Known-bad releases that have a clean earlier version', 'bad')
b.card(96, 392, 300, 110, 'Benign set', 'Many normal releases of popular packages', 'good')
b._seg(396, 307, 440, 307, False)
b._seg(396, 447, 440, 447, False)
b._seg(440, 307, 440, 447, False)
b.arrow(440, 377, 480, 377, 'From both sets to the pipeline')
b.card(480, 327, 300, 100, 'Detonate, diff, score', 'The same code as the real tool, nothing special-cased', 'obs', strong=True)
b.arrow(780, 377, 820, 377, 'From the pipeline to the score')
b.card(820, 327, 200, 100, 'Score per release', 'A number from 0 to 100', 'neutral')
b.arrow(1020, 377, 1060, 377, 'From the score to the threshold')
b.card(1060, 327, 280, 100, 'Apply the threshold', 'At or above the line counts as flagged', 'neutral')
b.band(64, 558, 1312, 340, label='COMPARE WITH THE KNOWN LABEL')
b.text(340, 608, 340, 'FLAGGED', size=12, weight=500, color=MUTED, mono=True)
b.text(760, 608, 340, 'NOT FLAGGED', size=12, weight=500, color=MUTED, mono=True)
b.text(96, 676, 180, 'MALICIOUS RELEASES', size=12, weight=500, color=MUTED, mono=True)
b.text(96, 806, 180, 'BENIGN RELEASES', size=12, weight=500, color=MUTED, mono=True)
b.card(300, 640, 380, 100, 'Caught', 'Malicious and flagged', 'good')
b.card(720, 640, 380, 100, 'Missed', 'Malicious but not flagged', 'bad')
b.card(300, 770, 380, 100, 'False alarm', 'Benign but flagged', 'bad')
b.card(720, 770, 380, 100, 'Correctly quiet', 'Benign and not flagged', 'good')
b.text(1130, 650, 210, 'Recall = caught / all malicious.', size=13, color=MUTED, lh=19)
b.text(1130, 780, 210, 'False-positive rate = false alarms / all benign.', size=13, color=MUTED, lh=19)
b.save('Pipeline.dc.html')

# Board 14: metrics
b = Board(1440, 970, 'Metrics and Honest Claims')
b.header('Metrics, thresholds and honest claims',
         'Two numbers, one dial, and one trap. Report counts, not just percentages.',
         [('good', 'Detection'), ('obs', 'Noise'), ('bait', 'Trade-off'), ('bad', 'Too far')])
b.band(64, 188, 1312, 250, label='THE TWO NUMBERS')
b.card(96, 252, 600, 150, 'Recall', 'Of the known-bad releases, how many scored above the line. Report it with the count, such as 7 of 9, never a bare percentage.', 'good')
b.card(744, 252, 600, 150, 'False-positive rate', 'Of the benign releases, how many scored above the line. Report it per 1,000 releases so the size of the noise is visible.', 'obs')
b.band(64, 478, 1312, 230, label='ONE DIAL: THE THRESHOLD')
b.card(96, 534, 400, 140, 'Line too low', 'Catches nearly every attack, but flags many benign releases', 'bad')
b.card(520, 534, 400, 140, 'Line in the middle', 'The point you choose, show on a curve, and defend', 'bait')
b.card(944, 534, 400, 140, 'Line too high', 'Quiet, but real attacks slip under it', 'bad')
b.band(64, 748, 1312, 190, label='THE BASE-RATE TRAP')
b.card(96, 804, 1248, 110, 'Rare attacks make small error rates expensive', 'Illustrative: out of 10,000 releases with a 1% false-positive rate you get about 100 false alarms, while real attacks might be a handful. That is why you report false alarms per 1,000 releases.', 'bait')
b.save('Metrics.dc.html')

# Board 15: safety and pitfalls
b = Board(1440, 980, 'Safe Handling and Pitfalls')
b.header('Safe handling, and ways to fool yourself',
         'Real malware needs a locked-down place to run. Real results need a test you cannot quietly game.',
         [('iso', 'Safety control'), ('bad', 'Result-breaking mistake'), ('bait', 'Wording mistake')])
b.band(64, 188, 1312, 300, label='SAFE HANDLING OF REAL SAMPLES')
for i, (t, s) in enumerate([
        ('Disposable VM', 'A separate cloud VM with nothing mounted. Delete it when done.'),
        ('No real secrets', 'Only honeytokens in the environment, never your own keys.'),
        ('Never commit samples', 'The repo holds package names and hashes, not the packages.'),
        ('Locked-down network', 'Offline or sinkholed. No path to real attacker hosts.')]):
    b.card(96 + i * 324, 252, 300, 200, t, s, 'iso')
b.band(64, 528, 1312, 400, label='WAYS TO FOOL YOURSELF')
b.card(96, 592, 616, 150, 'Tuning on the test set', 'Split the releases. Tune the weights on one part and report numbers only on the held-out part.', 'bad')
b.card(736, 592, 608, 150, 'Typosquats have no baseline', 'Most public malware samples are brand-new packages with no earlier version, so there is nothing to diff. Use compromised releases, or inject known behavior into real versions and label those synthetic.', 'bad')
b.card(96, 772, 616, 130, 'Hindsight lead time', 'Say would have flagged, not did flag. Compare with when the release was publicly reported.', 'bait')
b.card(736, 772, 608, 130, 'Cherry-picked benign set', 'Choose the benign packages before looking at results, and include noisy ones that legitimately download binaries or compile code.', 'bait')
b.save('Pitfalls.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
new = {
    'Pipeline.dc.html': {"x": 0, "y": 9080, "w": 1440, "h": 940, "title": "13 · The backtest pipeline"},
    'Metrics.dc.html': {"x": 1520, "y": 9080, "w": 1440, "h": 970, "title": "14 · Metrics and honest claims"},
    'Pitfalls.dc.html': {"x": 0, "y": 10140, "w": 1440, "h": 980, "title": "15 · Safe handling and pitfalls"},
}
for k, v in new.items():
    canvas['boards'][k] = v
    if k not in canvas['order']:
        canvas['order'].append(k)
canvas['notes']['t4'] = {"x": 0, "y": 8820, "text": "Backtest methodology", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok4')
