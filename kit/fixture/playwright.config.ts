import path from 'node:path';

import { e2eConfig } from '@simplegoapp/kit/e2e';

const config = e2eConfig({ root: path.resolve(__dirname, '../..'), server: './kit/fixture/.e2e/server' });

// the server is the one the "e2e" script builds, and serves the export of `export:web`
export default {
  ...config,
  // a file named for one project sets its own window: the other project would only run it a second time
  projects: config.projects?.map((project) => ({
    ...project,
    testIgnore: project.name === 'narrow' ? '**/*.wide.e2e.ts' : '**/*.narrow.e2e.ts',
  })),
  testDir: 'e2e',
  outputDir: 'test-results',
};
