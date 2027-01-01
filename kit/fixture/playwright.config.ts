import path from 'node:path';

import { e2eConfig } from '@simplegoapp/kit/e2e';

// the server is the one the "e2e" script builds, and serves the export of `export:web`
export default {
  ...e2eConfig({ root: path.resolve(__dirname, '../..'), server: './kit/fixture/.e2e/server' }),
  testDir: 'e2e',
  outputDir: 'test-results',
};
