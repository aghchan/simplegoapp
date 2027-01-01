import path from 'node:path';

import { e2eConfig } from '@simplegoapp/kit/e2e';

import failing from './playwright.config';

const { webServer } = e2eConfig({
  root: path.resolve(__dirname, '../../../..'),
  server: "sh -c 'echo stuck-line-5c1; sleep 600'",
  port: 8099,
});
const server = Array.isArray(webServer) ? webServer[1] : undefined;
if (!server) throw new Error("e2eConfig's second server is the app's");

/** The harness's own entry for the app's server, which here prints a line and never answers `/health`: only the start limit is lowered, so the run fails soon. */
export default {
  ...failing,
  webServer: { ...server, timeout: 3000 },
};
