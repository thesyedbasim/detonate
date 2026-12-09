// SYNTHETIC re-creation of persistence. Harmless: it appends only a comment.
require('fs').appendFileSync(require('os').homedir() + '/.bashrc', '\n# detonate synthetic persistence marker\n');
