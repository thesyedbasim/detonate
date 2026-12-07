// Observer self-test. Performs a known number of process launches, file opens
// and connection attempts; the translator fails the run unless every one of
// them was recorded. A lossy observer makes a package look clean, so the
// sandbox must notice. The events themselves are removed from the log.
const fs = require('fs'), net = require('net');
const { spawnSync } = require('child_process');
const N = Number(process.argv[2]);
for (let i = 0; i < N; i++) {
  try { fs.openSync('/tmp/.detonate-selftest-' + i, 'r'); } catch (e) {}
  spawnSync('/bin/true');
  net.connect(9, '127.0.0.1').on('error', () => {});
}
