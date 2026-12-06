import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

# Board 19: README structure
b = Board(1440, 960, 'README Structure')
b.header('The README, top to bottom',
         'A reader decides in about ten seconds. Put the idea, the proof and the honesty where they see them first.',
         [('neutral', 'README section'), ('good', 'Why it is there')])
b.band(64, 188, 1312, 740, label='SIX SECTIONS, IN THIS ORDER')
rows = [
    ('1 · Pitch and threat model', 'Two sentences on what it does and which attack it targets. Say what is out of scope.', 'The reader knows what it is and that you scoped it deliberately.'),
    ('2 · Demo', 'A short terminal recording and one sample report.', 'Seeing a Flag with reasons beats reading about it.'),
    ('3 · How it works', 'One diagram: sandbox, profile, diff, score.', 'Shows you can explain the system in one picture.'),
    ('4 · Results', 'Recall as counts, false positives per 1,000, the missed list.', 'The proof. Honest numbers are the strongest signal.'),
    ('5 · Limitations', 'Sleep evasion, gated payloads, small sample, synthetic cases.', 'Naming your own weaknesses builds trust.'),
    ('6 · Reproduce', 'Commands to run fixtures and rebuild the results.', 'A claim anyone can rerun is worth far more.'),
]
for i, (t, s, w) in enumerate(rows):
    top = 244 + i * 112
    b.card(96, top, 620, 92, t, s, 'neutral')
    b.card(744, top, 596, 92, 'Why it is there', w, 'good')
b.save('ReadmeStructure.dc.html')

# Board 20: results page
b = Board(1440, 940, 'Presenting Results')
b.header('Presenting the results',
         'Counts, not just percentages. Show what failed. Label synthetic cases as synthetic.',
         [('neutral', 'Results table'), ('good', 'Publish this'), ('bait', 'Be upfront about this')])
b.band(64, 188, 1312, 300, label='A RESULTS TABLE (SHAPE ONLY, FILL WITH REAL COUNTS)')
b.raw(96, 244, 700, 200,
      'Set                       Result<br>-----------------------------------------<br>Compromised releases      k of N flagged<br>Synthetic injected        k of N flagged<br>Benign releases           f false alarms per 1,000',
      'neutral', size=13)
b.text(836, 252, 500, 'Real compromised releases and synthetic injected ones are separate rows. Never blend them into one percentage.', size=13, color=MUTED, lh=19)
b.band(64, 528, 1312, 400, label='ALSO PUBLISH')
items = [('Missed list', 'Each miss with the reason it was missed.', 'good'),
         ('Threshold curve', 'Recall against false positives as the line moves.', 'good'),
         ('Method and split', 'Which releases tuned the weights and which were held out.', 'good'),
         ('Sample limits', 'How many cases there are and why that is small.', 'bait')]
for i, (t, s, k) in enumerate(items):
    b.card(96 + i * 324, 592, 300, 150, t, s, k)
b.card(96, 782, 1248, 110, 'A limitations section is a strength', 'Interviewers probe weak spots. If you listed them first, with reasons, you control that conversation.', 'good')
b.save('ResultsPage.dc.html')

# Board 21: demo flow
b = Board(1440, 840, 'The Demo Flow')
b.header('A ninety-second demo',
         'Five steps that tell the whole story with fixtures only. No real malware on screen.',
         [('neutral', 'Demo step'), ('good', 'Outcome shown'), ('bait', 'Honest ending')])
b.band(64, 188, 1312, 260, label='FIVE STEPS')
steps = [('Normal release', 'Run benign-noisy. Result: Pass.', 'good'),
         ('Attack fixture', 'Run reads-fake-npmrc. Result: Flag, 100.', 'good'),
         ('Open the report', 'Each point has a feature, a rule and evidence.', 'neutral'),
         ('Known miss', 'Run sleeps-first. Say why it escapes.', 'bait'),
         ('Backtest summary', 'Show the counts and the missed list.', 'neutral')]
for i, (t, s, k) in enumerate(steps):
    b.card(96 + i * 268, 252, 200, 130, t, s, k)
    if i < 4:
        b.arrow(296 + i * 268, 317, 364 + i * 268, 317, f'From {t} to {steps[i+1][0]}')
b.band(64, 488, 1312, 300, label='THREE FORMATS FROM ONE RUN')
for i, (t, s) in enumerate([('Terminal recording', 'A short recording embedded at the top of the README.'),
                            ('Sample report', 'A committed JSON report from a fixture run.'),
                            ('Walkthrough clip', 'A screen recording for a post or an interview.')]):
    b.card(96 + i * 424, 552, 400, 150, t, s, 'neutral')
b.save('DemoFlow.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
new = {
    'ReadmeStructure.dc.html': {"x": 0, "y": 14080, "w": 1440, "h": 960, "title": "19 · README structure"},
    'ResultsPage.dc.html': {"x": 1520, "y": 14080, "w": 1440, "h": 940, "title": "20 · Presenting results"},
    'DemoFlow.dc.html': {"x": 0, "y": 15160, "w": 1440, "h": 840, "title": "21 · The demo flow"},
}
for k, v in new.items():
    canvas['boards'][k] = v
    if k not in canvas['order']:
        canvas['order'].append(k)
canvas['notes']['t6'] = {"x": 0, "y": 13820, "text": "README, results and demo", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok6')
