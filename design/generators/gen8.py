import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
src = open(ROOT + '/design/generators/gen2.py').read()
exec(src.split('# =====================================================================\n# Board 6')[0])

b = Board(1440, 860, 'M0 Setup and Safety')
b.header('M0: setup and safety',
         'Two places run code, and they are kept apart. Real malware only ever goes to the disposable one.',
         [('neutral', 'Your Mac'), ('iso', 'Local VM, fake fixtures only'), ('bait', 'Disposable VM, real samples')])
b.band(64, 188, 1312, 340, label='WHERE THINGS RUN')
b.card(96, 252, 360, 230, 'Your Mac', 'Claude Code, your editor and the repo. It never runs untrusted code.', 'neutral')
b.arrow(456, 367, 560, 367, 'From your Mac to the local VM, project folder only', 'project folder')
b.card(560, 252, 360, 230, 'Local Linux VM', 'OrbStack or Lima. Builds the Go code and runs the fake fixtures.', 'iso')
b.card(1024, 252, 320, 230, 'Disposable cloud VM', 'Only for M6 and real samples. Nothing mounted. Deleted afterward.', 'bait')
b.band(64, 568, 1312, 250, label='M0 CHECKLIST')
for i, (t, s) in enumerate([
        ('Create the repo', 'Empty public repo with a README and a license.'),
        ('Set up the VM', 'Share only the project folder. Check what the tool shares by default.'),
        ('Budget alert', 'Set a small cloud budget with alerts before any VM exists.'),
        ('Smoke test', 'A trivial Go program builds and runs inside the VM.')]):
    b.card(96 + i * 324, 624, 300, 160, t, s, 'neutral')
b.save('M0.dc.html')

cj = os.path.join(OUT, 'canvas.json')
canvas = json.load(open(cj))
canvas['boards']['M0.dc.html'] = {"x": 0, "y": 17980, "w": 1440, "h": 860, "title": "23 · M0 setup and safety"}
if 'M0.dc.html' not in canvas['order']:
    canvas['order'].append('M0.dc.html')
canvas['notes']['t8'] = {"x": 0, "y": 17720, "text": "M0 walkthrough", "kind": "title1", "maxW": 2960}
json.dump(canvas, open(cj, 'w'), indent=1)
print('ok8')
