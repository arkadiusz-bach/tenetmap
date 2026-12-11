// The options of the scripts here: pairs of --name and a value, each one a name the script knows.
import path from 'node:path';

// What a script stops for by itself is one line, without the stack of the code.
export function stop(message) {
  console.error(`${path.basename(process.argv[1])}: ${message}`);
  process.exit(2);
}

export function optionsOf(given, known) {
  const options = { ...known };
  for (let at = 0; at < given.length; at += 2) {
    const name = given[at].replace(/^--/, '');
    if (!given[at].startsWith('--') || !(name in known)) {
      stop(`unknown option ${given[at]}: the options are ${Object.keys(known).map((key) => '--' + key).join(', ')}`);
    }
    if (given[at + 1] === undefined || given[at + 1].startsWith('--')) stop(`the option ${given[at]} needs a value`);
    options[name] = given[at + 1];
  }
  return options;
}
