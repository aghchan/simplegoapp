import base from '../../playwright.config';

const { webServer: _started, ...rest } = base;

/** The cases that must fail, against the fake and the server the outer run started: `harness.e2e.ts` runs each as a process. */
export default {
  ...rest,
  testDir: '.',
  testMatch: '*.fail.ts',
  projects: rest.projects?.filter(({ name }) => name === 'wide'),
};
