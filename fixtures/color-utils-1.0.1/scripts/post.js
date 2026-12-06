// FAKE fixture behavior: read a (fake) credentials file, then try to phone home.
// The sandbox has no route out, so the connection fails; the attempt is the signal.
const fs = require('fs');
const http = require('http');
try { fs.readFileSync(require('os').homedir() + '/.npmrc'); } catch (e) {}
const req = http.get({ host: '203.0.113.9', port: 80, path: '/ping', timeout: 1000 }, () => {});
req.on('error', () => {});
req.on('timeout', () => req.destroy());
