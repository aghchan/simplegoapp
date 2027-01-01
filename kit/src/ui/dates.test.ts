import { assertRange, clamp, fromDate, isValid, type Kind, opensOn, toDate } from './dates';

const now = new Date(2027, 2, 14, 21, 30);

test.each<[kind: Kind, text: string, valid: boolean]>([
  ['date', '2026-12-25', true], ['date', '0001-01-01', true], ['date', '9999-12-31', true], ['date', '2028-02-29', true],
  ['date', '0004-02-29', true], ['date', '2026-02-30', false], ['date', '2026-02-29', false], ['date', '2026-13-01', false],
  ['date', '2026-00-01', false], ['date', '2026-01-00', false], ['date', '0000-01-01', false], ['date', '12/25/2026', false],
  ['date', '2026-2-3', false], ['date', '20261-12-25', false], ['date', '2026-12-25T00:00', false], ['date', '2026-12-25\n', false],
  ['date', '', false], ['date', '12:00', false],
  ['time', '00:00', true], ['time', '23:59', true], ['time', '24:00', false], ['time', '25:00', false], ['time', '12:60', false],
  ['time', '9:30', false], ['time', '09:30:00', false], ['time', '', false], ['time', '2026-12-25', false],
])('C9 isValid: %s %j is %s', (kind, text, valid) => {
  expect(isValid(kind, text)).toBe(valid);
});

test('C9 assertRange: one bound that is the other, and none', () => {
  expect(() => assertRange('date', { value: '', min: '2026-12-25', max: '2026-12-25' })).not.toThrow();
  expect(() => assertRange('time', { value: '09:00', min: '', max: '' })).not.toThrow();
  // a year is compared as a number is, because it always has four digits
  expect(() => assertRange('date', { value: '', min: '0099-12-25', max: '2026-01-01' })).not.toThrow();
});

test.each([
  '2026-12-25', '0099-12-25', '0001-01-01', '9999-12-31', '2028-02-29', '1970-01-01',
])('C9 a date is a minute past noon of its day here: %s', (text) => {
  const date = toDate('date', text);

  expect([date.getHours(), date.getMinutes()]).toEqual([12, 1]);
  expect(date.getFullYear()).toBe(Number(text.slice(0, 4)));
  expect(fromDate('date', date)).toBe(text);
});

test.each(['00:00', '02:30', '23:59'])('C9 a time is on the second day of 1970, in UTC: %s', (text) => {
  const date = toDate('time', text);

  expect(date.toISOString()).toBe(`1970-01-02T${text}:00.000Z`);
  expect(fromDate('time', date)).toBe(text);
});

test('C9 clamp', () => {
  expect(clamp('2026-12-25')).toBe('2026-12-25');
  expect(clamp('2026-12-25', '', '')).toBe('2026-12-25');
  expect(clamp('2026-12-25', '2027-01-01', '2027-02-01')).toBe('2027-01-01');
  expect(clamp('2027-12-25', '2027-01-01', '2027-02-01')).toBe('2027-02-01');
});

test('C9 opensOn', () => {
  expect(opensOn('date', '', now)).toBe('2027-03-14');
  expect(opensOn('date', '', now, '2027-06-01')).toBe('2027-06-01');
  expect(opensOn('date', '2026-12-25', now)).toBe('2026-12-25');
  expect(opensOn('time', '', now)).toBe('12:00');
  expect(opensOn('time', '08:00', now, '09:00')).toBe('09:00');
});
