import failing from './playwright.config';

/** A server that prints a line and never answers `/health`, with the start limit lowered so the run fails soon. */
export default {
  ...failing,
  webServer: {
    command: "sh -c 'echo stuck-line-5c1; sleep 600'",
    url: 'http://localhost:8099/health',
    timeout: 3000,
    stdout: 'pipe' as const,
    stderr: 'pipe' as const,
    reuseExistingServer: false,
  },
};
