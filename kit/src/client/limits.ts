// All in milliseconds. The design's "Timings and limits" says how each was chosen.

/** How long a request may take, its body included: a sleeping free host needs about 60 s to wake. */
export const requestLimit = 75_000;
/** How long a request waits before the screen says that the server may be waking up. */
export const wakingAfter = 5_000;
/** For how long a screen shown again asks for nothing. */
export const freshFor = 60_000;
/** The phone writes a query that keeps changing at most this often. */
export const saveEvery = 1_000;
/** How long the phone's saved copy may take to open, and to be cleared. */
export const openLimit = 10_000;
/** The wait before each of a query's retries, when the answer names none. */
export const retryAfterFailures = [1_000, 2_000];
/** How long the server keeps a phone's sign-in code (pkg/auth/CLAUDE.md, "The handoff"). */
export const codeLife = 60_000;
