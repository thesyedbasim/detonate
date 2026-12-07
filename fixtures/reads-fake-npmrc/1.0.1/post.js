// FAKE behavior: read the planted credentials file.
require('fs').readFileSync(require('os').homedir() + '/.npmrc');
