/** who the server says is signed in */
export type Person = { subject: string; email: string };

export const isPerson = (body: unknown): body is Person => {
  const { subject, email } = (body ?? {}) as Partial<Person>;

  return typeof subject === 'string' && typeof email === 'string';
};
