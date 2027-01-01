import type { Page, PlaywrightTestArgs, PlaywrightTestConfig, PlaywrightTestOptions, PlaywrightWorkerArgs, PlaywrightWorkerOptions, TestType } from '@playwright/test';

export interface E2EOptions {
  /** the absolute path of the directory that holds the app's go.mod and config.yml; both commands run there */
  root: string;
  /** the command that starts the app's built server */
  server: string;
  /** default 8080 */
  port?: number;
}
export function e2eConfig(options: E2EOptions): PlaywrightTestConfig;
export const test: TestType<PlaywrightTestArgs & PlaywrightTestOptions, PlaywrightWorkerArgs & PlaywrightWorkerOptions>;
/** sets the fake WorkOS's user, then signs in through the real screens */
export function signIn(page: Page, user: { id: string; email: string }): Promise<void>;
