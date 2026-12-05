const { createFs882VmDefaults } = require('./helpers/fs882VmDefaults.cjs');
const { runFs882TestActions } = require('./helpers/fs882VmRunner.cjs');
const { getTwoPageDeps, attachTwoPageReadersVm } = require('./helpers/twoPageReadersVm.cjs');
const { attachLongVegTitleStatsVm } = require('./helpers/longVegVm.cjs');

module.exports = {
  createFs882VmDefaults,
  runFs882TestActions,
  getTwoPageDeps,
  attachTwoPageReadersVm,
  attachLongVegTitleStatsVm,
};
