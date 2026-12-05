const { readFileSync } = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const VM_ACTION_FILES = [
  'fs882VmLoadSave.vm.js',
  'fs882VmWorkbench.vm.js',
  'fs882VmChildDrafts.vm.js',
  'fs882VmSivi.vm.js',
];

let cachedFs882VmJs = null;

function getFs882VmSource() {
  if (cachedFs882VmJs === null) {
    cachedFs882VmJs = VM_ACTION_FILES.map((file) => readFileSync(path.join(__dirname, file), 'utf8')).join('\n');
  }
  return cachedFs882VmJs;
}

function runFs882TestActions(context, names, values = {}) {
  const base = getFs882VmSource();
  const overrides = Object.keys(values)
    .filter((k) => typeof values[k] === 'function' && !names.includes(k))
    .map((k) => `${k} = __values[${JSON.stringify(k)}];`)
    .join('\n');
  context.__values = values;
  vm.runInContext(`${base}\n${overrides}\nthis.actions = {${names.join(',')}};`, context);
  delete context.__values;
}

module.exports = {
  runFs882TestActions,
};
