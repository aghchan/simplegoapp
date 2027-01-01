/** why a sign-in did not work, as the server names it */
export const signInErrors = ['expired', 'denied', 'unavailable', 'restart', 'invalid_request', 'not_allowed'] as const;
export type SignInError = (typeof signInErrors)[number];

export const readReason = (value: string): SignInError => signInErrors.find((error) => error === value) ?? 'unavailable';
