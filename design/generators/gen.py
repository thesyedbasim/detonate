import os, json
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

OUT = ROOT + '/design/boards'
os.makedirs(OUT, exist_ok=True)

INK = '#14202B'
MUTED = '#34465A'
GROUND = '#F5F7F9'
LINE = '#4A5A6A'
BAND = ('#E9EDF2', '#C3CCD6')
SANS = "'IBM Plex Sans', system-ui, sans-serif"
MONO = "'IBM Plex Mono', ui-monospace, monospace"
KINDS = {
    'neutral': ('#FFFFFF', '#7B8A99'),
    'bad': ('#FDECEA', '#B42318'),
    'iso': ('#D3EEE9', '#0F766E'),
    'obs': ('#E1EAFB', '#2B59C3'),
    'bait': ('#FDF1D6', '#A15C07'),
    'good': ('#E1F3E7', '#1F7A3D'),
}

HEAD = """<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>__TITLE__</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
<link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500&family=IBM+Plex+Sans:wght@400;500;600&display=swap" rel="stylesheet">
<style>
body{margin:0}
</style>
</helmet>
"""
TAIL = """
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{"$preview":{"width":__W__,"height":__H__}}'>
class Component extends DCLogic {
renderVals() {
return {};
}
}
</script>
</body>
</html>
"""


def tw(text, per=7.2, pad=10):
    w = int(len(text) * per) + pad
    return w + (w % 2)


class Board:
    def __init__(self, W, H, title):
        self.W, self.H, self.title = W, H, title
        self.bands, self.arrows, self.cards, self.labels = [], [], [], []
        self.n = 0

    # ---------- elements ----------
    def band(self, x, y, w, h, fill=BAND[0], border=BAND[1], dashed=False, label=None, lcolor=MUTED):
        st = 'dashed' if dashed else 'solid'
        bw = 1.5 if dashed else 1
        self.bands.append(
            f'<div style="position: absolute; left: {x}px; top: {y}px; width: {w}px; height: {h}px; box-sizing: border-box; background: {fill}; border: {bw}px {st} {border}; border-radius: 14px"></div>')
        if label:
            self.labels.append(
                f'<div style="position: absolute; left: {x+24}px; top: {y+16}px; font-family: {MONO}; font-size: 12px; line-height: 16px; letter-spacing: 0.08em; font-weight: 500; color: {lcolor}">{label}</div>')

    def card(self, x, y, w, h, title, sub, kind='neutral', dashed=False, strong=False):
        bg, bd = KINDS[kind]
        bw = 2 if strong else 1.5
        if strong:
            bd = INK
        st = 'dashed' if dashed else 'solid'
        self.cards.append(
            f'<div style="position: absolute; left: {x}px; top: {y}px; width: {w}px; height: {h}px; box-sizing: border-box; padding: 10px; display: flex; align-items: center; justify-content: center; text-align: center; background: {bg}; border: {bw}px {st} {bd}; border-radius: 10px; color: {INK}; line-height: 1.3">'
            f'<span><b style="font-size: 15px; font-weight: 600">{title}</b><br><span style="font-size: 12.5px; font-weight: 400; color: {MUTED}">{sub}</span></span></div>')

    def text(self, x, y, w, html, size=14, weight=400, color=INK, mono=False, lh=None, align='left'):
        lh = lh or int(size * 1.45)
        ff = MONO if mono else SANS
        self.labels.append(
            f'<div style="position: absolute; left: {x}px; top: {y}px; width: {w}px; font-family: {ff}; font-size: {size}px; line-height: {lh}px; font-weight: {weight}; color: {color}; text-align: {align}">{html}</div>')

    def label_above(self, cx, y, text):
        w = tw(text)
        self.labels.append(
            f'<div style="position: absolute; left: {int(cx - w/2)}px; top: {y-28}px; width: {w}px; text-align: center; font-size: 13px; line-height: 16px; color: {MUTED}">{text}</div>')

    def label_side(self, x, ymid, text):
        w = tw(text)
        self.labels.append(
            f'<div style="position: absolute; left: {x+12}px; top: {ymid-8}px; width: {w}px; text-align: left; font-size: 13px; line-height: 16px; color: {MUTED}">{text}</div>')

    def label_at(self, cx, top, text):
        w = tw(text)
        self.labels.append(
            f'<div style="position: absolute; left: {int(cx - w/2)}px; top: {top}px; width: {w}px; text-align: center; font-size: 13px; line-height: 16px; color: {MUTED}">{text}</div>')

    # ---------- arrows ----------
    def _seg(self, x1, y1, x2, y2, head, aria=None, color=LINE):
        if y1 == y2:
            left, n, top = min(x1, x2), abs(x2 - x1), y1 - 4
            right = x2 > x1
            if head:
                path = f'M 0 4 L {n-4} 4' if right else f'M {n} 4 L 4 4'
            else:
                path = f'M 0 4 L {n} 4'
            pos = f'left: {left}px; top: {top}px; width: {n}px; height: 8px'
            wh = (n, 8)
        else:
            top, n, left = min(y1, y2), abs(y2 - y1), x1 - 4
            down = y2 > y1
            if head:
                path = f'M 4 0 L 4 {n-4}' if down else f'M 4 {n} L 4 4'
            else:
                path = f'M 4 0 L 4 {n}'
            pos = f'left: {left}px; top: {top}px; width: 8px; height: {n}px'
            wh = (8, n)
        sty = f'position: absolute; {pos}; overflow: visible; fill: none; stroke: {color}; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round'
        if head:
            self.n += 1
            mid = f'dc-arrow-head-filled-{self.n}'
            defs = (f'<defs><marker id="{mid}" orient="auto" markerWidth="5" markerHeight="5" refX="2" refY="2" overflow="visible">'
                    f'<path d="M0 0 L4 2 L0 4 Z" fill="{color}" stroke="none" style="stroke: none; fill: {color}; fill: context-stroke"/></marker></defs>')
            body = f'{defs}<path d="{path}" marker-end="url(#{mid})"></path>'
            attrs = f'role="img" aria-label="{aria}"'
        else:
            body = f'<path d="{path}"></path>'
            attrs = 'aria-hidden="true"'
        self.arrows.append(
            f'<svg {attrs} width="{wh[0]}" height="{wh[1]}" viewBox="0 0 {wh[0]} {wh[1]}" preserveAspectRatio="none" style="{sty}">{body}</svg>')

    @staticmethod
    def _tip(x1, y1, x2, y2):
        if y1 == y2:
            return (x2 - 1 if x2 > x1 else x2 + 1, y2)
        return (x2, y2 - 1 if y2 > y1 else y2 + 1)

    def arrow(self, x1, y1, x2, y2, aria, label=None, mode='above', lcx=None):
        tx, ty = self._tip(x1, y1, x2, y2)
        self._seg(x1, y1, tx, ty, True, aria)
        if label:
            if mode == 'above':
                self.label_above(lcx if lcx is not None else (x1 + x2) / 2, y1, label)
            else:
                self.label_side(x1, (y1 + y2) // 2, label)

    def bent(self, pts, aria):
        for i in range(len(pts) - 2):
            self._seg(pts[i][0], pts[i][1], pts[i + 1][0], pts[i + 1][1], False)
        (x1, y1), (x2, y2) = pts[-2], pts[-1]
        tx, ty = self._tip(x1, y1, x2, y2)
        self._seg(x1, y1, tx, ty, True, aria)

    # ---------- chrome ----------
    def header(self, title, sub, legend):
        self.labels.append(
            f'<div style="position: absolute; left: 64px; top: 64px; font-size: 28px; line-height: 34px; font-weight: 600; letter-spacing: -0.01em">{title}</div>')
        self.labels.append(
            f'<div style="position: absolute; left: 64px; top: 104px; width: 1100px; font-size: 15px; line-height: 22px; color: {MUTED}">{sub}</div>')
        items = []
        for kind, text in legend:
            if kind == 'dashed':
                bg, bd, st, bw = '#FFFFFF', KINDS['neutral'][1], 'dashed', 1.5
            elif kind == 'strong':
                bg, bd, st, bw = '#FFFFFF', INK, 'solid', 2
            else:
                bg, bd = KINDS[kind]
                st, bw = 'solid', 1.5
            items.append(
                f'<span style="display: inline-flex; align-items: center; gap: 7px"><span style="display: inline-block; width: 14px; height: 14px; box-sizing: border-box; border-radius: 4px; background: {bg}; border: {bw}px {st} {bd}"></span>{text}</span>')
        self.labels.append(
            f'<div style="position: absolute; left: 64px; top: 142px; display: flex; flex-wrap: wrap; gap: 8px 24px; font-size: 13px; line-height: 18px; color: {INK}">{"".join(items)}</div>')

    def html(self):
        root = (f'<div style="position: relative; width: {self.W}px; height: {self.H}px; background: {GROUND}; color: {INK}; font-family: {SANS}; overflow: hidden">\n'
                + '\n'.join(self.bands + self.arrows + self.cards + self.labels) + '\n</div>')
        return (HEAD.replace('__TITLE__', self.title) + root
                + TAIL.replace('__W__', str(self.W)).replace('__H__', str(self.H)))

    def save(self, name):
        with open(os.path.join(OUT, name), 'w') as f:
            f.write(self.html())


# =====================================================================
# Board 1: pipeline
# =====================================================================
b = Board(1440, 764, 'Detonate Pipeline')
b.header('Detonate pipeline',
         'A package release goes in at the top left. A scored behavior diff comes out at the bottom right.',
         [('iso', 'Isolation layer'), ('obs', 'Observer'), ('neutral', 'Pipeline step'),
          ('dashed', 'Optional in v1: skip it when you compare two versions by hand'), ('strong', 'Core idea')])
b.band(64, 188, 1312, 220, label='1 · COLLECT AND DETONATE')
b.band(64, 480, 1312, 220, label='2 · COMPARE AND DECIDE')
W_, H_ = 168, 120
r1 = [96, 360, 624, 888, 1152]
r2 = [96, 312, 528, 744, 960, 1176]
row1 = [
    ('Registry feeds', 'npm changes feed and PyPI RSS and JSON API', 'neutral', False),
    ('Feed watcher', 'Spots new versions of watched packages', 'neutral', True),
    ('Job queue', 'Redis or SQS. Buffers bursts and retries failures', 'neutral', True),
    ('Detonation worker', 'Fetches the package and its dependencies, then starts the sandbox', 'neutral', False),
    ('Sandbox', 'gVisor in a throwaway VM. Runs install, then import', 'iso', False),
]
for x, (t, s, k, d) in zip(r1, row1):
    b.card(x, 244, W_, H_, t, s, k, dashed=d)
labs = ['releases', 'enqueue', 'job', 'starts']
names1 = [c[0] for c in row1]
for i in range(4):
    b.arrow(r1[i] + W_, 304, r1[i + 1], 304, f'From {names1[i]} to {names1[i+1]}, {labs[i]}', labs[i])
row2 = [
    ('Raw telemetry', 'Process execs, file opens and network lookups', 'obs', False, False),
    ('Normalizer', 'Strips temp paths and PIDs, groups files by category', 'neutral', False, False),
    ('Behavior profile', 'One JSON document per package version', 'neutral', False, False),
    ('Differ', 'Features of version N minus version N-1. Only what is new', 'neutral', False, True),
    ('Scorer', 'Weighted rules give 0 to 100. A honeytoken touch is 100', 'neutral', False, False),
    ('Report', 'Side-by-side diff with the reasons for the score', 'neutral', False, False),
]
for x, (t, s, k, d, st) in zip(r2, row2):
    b.card(x, 536, W_, H_, t, s, k, dashed=d, strong=st)
names2 = [c[0] for c in row2]
for i in range(5):
    b.arrow(r2[i] + W_, 596, r2[i + 1], 596, f'From {names2[i]} to {names2[i+1]}')
# carriage return from Sandbox to Raw telemetry
b.bent([(1236, 364), (1236, 444), (180, 444), (180, 536)],
       'From Sandbox down and back to Raw telemetry, the recorded events and network log')
b.label_above(708, 444, 'recorded events and network log')
b.save('Main.dc.html')

# =====================================================================
# Board 2: inside the sandbox
# =====================================================================
b = Board(1440, 1060, 'Inside the Sandbox')
b.header('Inside the sandbox',
         'What happens when a package asks to read ~/.npmrc, and where the evidence comes out.',
         [('bad', 'Untrusted package code'), ('iso', 'Isolation layer'), ('obs', 'Observer'),
          ('bait', 'Honeytoken bait'), ('neutral', 'Host component')])
b.band(64, 188, 1312, 808, label='DISPOSABLE VM · NOTHING REAL ON IT · DELETED AFTER THE RUN')
b.band(96, 236, 588, 724, fill='#DDF0EC', border='#0F766E', dashed=True, label='GVISOR SANDBOX (RUNSC)', lcolor='#0B5A52')
# cards
b.card(128, 310, 220, 100, 'Package under test', 'npm install, then require or import. Treated as hostile.', 'bad')
b.card(440, 300, 220, 420, 'Sentry',
       'A fake Linux kernel written in Go.<br><br>Answers every syscall itself: files, processes, memory and its own network stack.<br><br>The package never talks to the real kernel.',
       'iso')
b.card(440, 800, 220, 100, 'Gofer', 'The only process allowed to open files on the host', 'iso')
b.card(128, 780, 220, 140, 'Fake home directory',
       '~/.npmrc, ~/.aws/credentials, GITHUB_TOKEN. Every value is a honeytoken, so any read is an alert.', 'bait')
b.card(800, 310, 220, 100, 'Host Linux kernel', 'Sees only the Sentry, and only a few dozen allowed calls', 'neutral')
b.card(800, 470, 220, 100, 'DNS sinkhole and proxy', 'Answers every lookup with a fake address and logs the name and request', 'obs')
b.card(800, 630, 220, 100, 'Syscall trace stream', 'One event per exec, open and connect, emitted by the Sentry', 'obs')
b.card(1120, 440, 220, 320, 'Raw telemetry',
       'Every process, file open and network attempt, with timestamps.<br><br>Written to files before the VM is thrown away.', 'obs')
# arrows
b.arrow(348, 360, 440, 360, 'From Package under test to Sentry, syscalls', 'syscalls')
b.arrow(550, 720, 550, 800, 'From Sentry to Gofer, file requests such as open ~/.npmrc', 'open ~/.npmrc', mode='side')
b.arrow(440, 850, 348, 850, 'From Gofer to Fake home directory, serves the file', 'serves')
b.arrow(660, 360, 800, 360, 'From Sentry to Host Linux kernel, a few dozen allowed calls', 'few dozen', lcx=742)
b.arrow(660, 520, 800, 520, 'From Sentry to DNS sinkhole and proxy, network traffic', 'dns, http', lcx=742)
b.arrow(660, 680, 800, 680, 'From Sentry to Syscall trace stream, events', 'events', lcx=742)
b.arrow(1020, 520, 1120, 520, 'From DNS sinkhole and proxy to Raw telemetry, logs', 'logs')
b.arrow(1020, 680, 1120, 680, 'From Syscall trace stream to Raw telemetry, logs', 'logs')
b.text(1120, 784, 220, 'Leaves the VM as files. Next stop: the normalizer.', size=13, color=MUTED, lh=19)
b.save('Sandbox.dc.html')

# =====================================================================
# Board 3: docker vs gvisor
# =====================================================================
b = Board(1440, 892, 'Why gVisor Not Just Docker')
b.header('Why gVisor, not just Docker',
         'Where a syscall goes in each design, and what an attacker must break to escape.',
         [('bad', 'Untrusted package code'), ('iso', 'Isolation layer'), ('neutral', 'Host component')])
b.band(64, 188, 620, 640, label='DOCKER CONTAINER (RUNC)')
b.band(756, 188, 620, 640, fill='#DDF0EC', border='#0F766E', dashed=True, label='GVISOR (RUNSC)', lcolor='#0B5A52')
b.card(244, 264, 260, 90, 'Package process', 'Untrusted install script', 'bad')
b.card(244, 590, 260, 110, 'Host Linux kernel',
       'Hundreds of syscalls and millions of lines of code, shared with everything else on the machine.', 'neutral')
b.arrow(374, 354, 374, 590, 'From Package process straight to Host Linux kernel, any syscall', 'any syscall, straight through', mode='side')
b.card(936, 264, 260, 90, 'Package process', 'Untrusted install script', 'bad')
b.card(936, 424, 260, 110, 'Sentry (user-space kernel)',
       'Written in Go. Answers the package syscalls itself and calls the host only a few dozen times.', 'iso')
b.card(936, 590, 260, 110, 'Host Linux kernel', 'Never sees the package. Sees only the Sentry.', 'neutral')
b.arrow(1066, 354, 1066, 424, 'From Package process to Sentry, syscall', 'syscall', mode='side')
b.arrow(1066, 534, 1066, 590, 'From Sentry to Host Linux kernel, a few dozen calls', 'few dozen', mode='side')
b.text(88, 728, 572, 'One bug in the shared kernel and the package owns the machine.', size=15, weight=600, color='#8A1C12', lh=20)
b.text(780, 728, 572, 'The package must break the Sentry first, then find a bug in the few dozen calls it is allowed.', size=15, weight=600, color='#0B5A52', lh=20)
b.save('Syscalls.dc.html')

# =====================================================================
# Board 4: telemetry options
# =====================================================================
b = Board(1440, 936, 'How to Watch the Package')
b.header('How to watch the package',
         'eBPF on the host sees almost nothing useful under gVisor. Three ways to get real events.',
         [('bad', 'Untrusted package code'), ('iso', 'Isolation layer'), ('obs', 'Observer'),
          ('good', 'Real events recorded'), ('neutral', 'Shared host')])
cols = [
    ('THE PROBLEM', 'gVisor with host-level eBPF',
     [('Package', 'npm install script', 'bad'),
      ('gVisor Sentry', 'Handles the syscall itself', 'iso'),
      ('eBPF on the host', 'Tetragon or Falco on the host kernel', 'obs'),
      ('Nearly blind', 'Sees the Sentry own calls, not the package calls', 'bad')],
     ['syscall', 'host calls', 'records']),
    ('OPTION A · RECOMMENDED', 'gVisor with its own trace feed',
     [('Package', 'npm install script', 'bad'),
      ('gVisor Sentry', 'Handles the syscall itself', 'iso'),
      ('Falco, gVisor mode', 'Reads events the Sentry emits', 'obs'),
      ('Real events', 'Exec, open and connect as the package made them', 'good')],
     ['syscall', 'trace events', 'records']),
    ('OPTION B · SIMPLE FALLBACK', 'Plain Docker, eBPF on the host',
     [('Package', 'npm install script', 'bad'),
      ('Shared host kernel', 'runc container, no extra wall', 'neutral'),
      ('eBPF (Tetragon)', 'Watches the kernel directly', 'obs'),
      ('Real events', 'Weaker isolation: the VM itself must be disposable', 'good')],
     ['syscall', 'kernel events', 'records']),
    ('OPTION C · LATER', 'Firecracker microVM, eBPF inside',
     [('Package', 'npm install script', 'bad'),
      ('Guest kernel', 'Own kernel inside a Firecracker microVM', 'iso'),
      ('eBPF in the guest', 'Watches the guest kernel', 'obs'),
      ('Real events', 'Strongest isolation, most setup work', 'good')],
     ['syscall', 'guest events', 'records']),
]
rows = [296, 444, 592, 740]
for ci, (tag, head, cards, labs) in enumerate(cols):
    left = 64 + ci * 338
    problem = ci == 0
    b.band(left, 188, 298, 684, fill=('#FBEFEE' if problem else BAND[0]), border=('#B42318' if problem else BAND[1]),
           dashed=problem, label=None)
    b.labels.append(
        f'<div style="position: absolute; left: {left+20}px; top: 204px; font-family: {MONO}; font-size: 12px; line-height: 16px; letter-spacing: 0.06em; font-weight: 500; color: {"#8A1C12" if problem else MUTED}">{tag}</div>')
    b.text(left + 20, 228, 258, head, size=15, weight=600, lh=20)
    cx = left + 149
    for ri, (t, s, k) in enumerate(cards):
        b.card(left + 40, rows[ri], 218, 92, t, s, k)
    for ri in range(3):
        b.arrow(cx, rows[ri] + 92, cx, rows[ri + 1],
                f'From {cards[ri][0]} to {cards[ri+1][0]}, {labs[ri]}', labs[ri], mode='side')
b.save('Telemetry.dc.html')

# =====================================================================
# Board 5: glossary (a page, not a diagram)
# =====================================================================
terms = [
    ('BASICS', 'neutral', 'Kernel and syscalls',
     'The kernel is the core of the OS and the only code that touches hardware. Programs ask it for everything through syscalls such as open, connect and execve.',
     'Recording syscalls means recording everything the package does.'),
    ('BASICS', 'neutral', 'Container (Docker, runc)',
     'A normal process on the host kernel that Linux has been told to lie to, using namespaces (private views), cgroups (resource limits) and seccomp (blocked calls).',
     'Fine for your own code. A weak wall for malware, because the kernel is shared.'),
    ('ISOLATION', 'iso', 'gVisor (runsc)',
     'Google sandbox runtime that puts a user-space kernel between the container and the real one. A drop-in replacement for runc.',
     'The main isolation layer around the package.'),
    ('ISOLATION', 'iso', 'Sentry',
     'gVisor fake kernel, written in Go. It implements Linux behavior itself and reaches the host through only a few dozen allowed calls.',
     'Also the place where syscall events can be traced.'),
    ('ISOLATION', 'iso', 'Gofer',
     'gVisor helper process that is the only one allowed to open files on the host, on behalf of the Sentry.',
     'Serves the fake home directory with its honeytokens.'),
    ('ISOLATION', 'iso', 'Firecracker',
     'AWS micro-VM monitor that boots a small VM in around a hundred milliseconds. It is what Lambda runs on.',
     'Option C for the sandbox: strongest isolation, most work.'),
    ('OBSERVER', 'obs', 'eBPF',
     'Lets you load small, verified programs into the running kernel to watch events such as exec, open and connect. Fast, and needs no kernel changes.',
     'Kernel-level telemetry, when not running under gVisor.'),
    ('OBSERVER', 'obs', 'Falco',
     'Open-source runtime security tool. Collects syscall events and checks them against rules. Has a gVisor integration.',
     'Candidate event collector for Option A.'),
    ('OBSERVER', 'obs', 'Tetragon',
     'eBPF-based security observability from the Cilium project. Tracing policies choose which events to record.',
     'The alternative collector for plain Docker.'),
    ('BAIT', 'bait', 'Honeytoken',
     'A fake secret planted where malware looks: ~/.npmrc, ~/.aws/credentials, GITHUB_TOKEN. Looks real, is worthless.',
     'Any read is an alert, with almost no false positives.'),
    ('NETWORK', 'good', 'DNS sinkhole',
     'A DNS server that answers every lookup with a fake address and logs the name that was asked for.',
     'Captures the domain malware tries to reach, even when no connection succeeds.'),
    ('NETWORK', 'good', 'Local package mirror',
     'A private registry on your own machine, such as Verdaccio. The package and its dependencies are fetched first, then installed with no internet.',
     'Any network attempt during install becomes a signal.'),
]
cards_html = []
for tag, kind, name, what, use in terms:
    bg, bd = KINDS[kind]
    cards_html.append(
        f'<div style="display: flex; flex-direction: column; gap: 10px; padding: 18px; box-sizing: border-box; background: #FFFFFF; border: 1px solid {BAND[1]}; border-radius: 10px">'
        f'<div style="display: flex; align-items: center; gap: 10px"><span style="font-family: {MONO}; font-size: 11px; line-height: 16px; letter-spacing: 0.06em; font-weight: 500; padding: 2px 8px; border-radius: 4px; background: {bg}; border: 1px solid {bd}; color: {INK}">{tag}</span>'
        f'<span style="font-family: {MONO}; font-size: 16px; line-height: 22px; font-weight: 500">{name}</span></div>'
        f'<div style="font-size: 14px; line-height: 21px">{what}</div>'
        f'<div style="font-size: 13px; line-height: 19px; color: {MUTED}"><b style="font-weight: 600; color: {INK}">In Detonate:</b> {use}</div>'
        f'</div>')
root = (f'<div style="width: 1440px; height: 1240px; box-sizing: border-box; padding: 64px; display: flex; flex-direction: column; gap: 28px; background: {GROUND}; color: {INK}; font-family: {SANS}">'
        f'<div style="display: flex; flex-direction: column; gap: 6px"><div style="font-size: 28px; line-height: 34px; font-weight: 600; letter-spacing: -0.01em">Glossary</div>'
        f'<div style="font-size: 15px; line-height: 22px; color: {MUTED}">Every component in the design, in plain language, with its job in Detonate.</div></div>'
        f'<div style="display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; align-items: start">'
        + ''.join(cards_html) + '</div></div>')
html = (HEAD.replace('__TITLE__', 'Detonate Glossary') + root
        + TAIL.replace('__W__', '1440').replace('__H__', '1240'))
with open(os.path.join(OUT, 'Glossary.dc.html'), 'w') as f:
    f.write(html)

# =====================================================================
# canvas.json
# =====================================================================
canvas = {
    "v": 3,
    "createdOnFiles": {"v": 1, "at": "2026-12-04T12:00:00Z"},
    "title": "Detonate Sandbox Architecture",
    "launch": {"view": "canvas"},
    "pages": [],
    "boards": {
        "Main.dc.html": {"x": 0, "y": 0, "w": 1440, "h": 764, "title": "1 · Pipeline"},
        "Sandbox.dc.html": {"x": 1520, "y": 0, "w": 1440, "h": 1060, "title": "2 · Inside the sandbox"},
        "Syscalls.dc.html": {"x": 0, "y": 1180, "w": 1440, "h": 892, "title": "3 · Docker vs gVisor"},
        "Telemetry.dc.html": {"x": 1520, "y": 1180, "w": 1440, "h": 936, "title": "4 · Watching the package"},
        "Glossary.dc.html": {"x": 0, "y": 2236, "w": 1440, "h": 1240, "title": "5 · Glossary"},
    },
    "order": ["Main.dc.html", "Sandbox.dc.html", "Syscalls.dc.html", "Telemetry.dc.html", "Glossary.dc.html"],
    "notes": {"t1": {"x": 0, "y": -260, "text": "Detonate sandbox architecture", "kind": "title1", "maxW": 2960}},
    "designSystems": [],
}
with open(os.path.join(OUT, 'canvas.json'), 'w') as f:
    json.dump(canvas, f, indent=1)
print('ok')
