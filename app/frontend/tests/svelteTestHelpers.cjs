const {
  SRC_ROOT,
  buildSrcIndex,
  srcPath,
  readSrc,
  srcFiles,
  canonicalLocalSpecifier,
  resolveDependency,
} = require('./helpers/srcResolver.cjs');
const {
  serverComponent,
  loadTypeScript,
  loadReactiveRuneModule,
  presentationHelpers,
  qualityPreferenceHelpers,
  noopNotificationsStub,
  serverReads,
} = require('./helpers/moduleLoader.cjs');
const {
  readFS882Composite,
  readShellComposite,
  readSidebarComposite,
  readPlotProfileComposite,
  readTwoPageComposite,
  readProjectPlotProfileComposite,
  readProjectAdminComposite,
  readReportComposite,
  renderShellDeferredViews,
} = require('./helpers/composites.cjs');
const {
  createFS882TestController,
  createTestReportOperationGuard,
} = require('./helpers/reactiveHarnesses.cjs');
const { componentFunctions } = require('./helpers/componentFunctions.cjs');

module.exports = {
  SRC_ROOT,
  buildSrcIndex,
  srcPath,
  readSrc,
  srcFiles,
  canonicalLocalSpecifier,
  resolveDependency,
  serverComponent,
  loadTypeScript,
  loadReactiveRuneModule,
  createFS882TestController,
  readFS882Composite,
  readShellComposite,
  readSidebarComposite,
  readPlotProfileComposite,
  readTwoPageComposite,
  readProjectPlotProfileComposite,
  readProjectAdminComposite,
  readReportComposite,
  renderShellDeferredViews,
  createTestReportOperationGuard,
  componentFunctions,
  presentationHelpers,
  qualityPreferenceHelpers,
  noopNotificationsStub,
  serverReads,
};
