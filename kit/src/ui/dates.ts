import type { Field, Value } from './types';

export type Kind = 'date' | 'time';

/** the props of both fields; `value`, `min` and `max` are `YYYY-MM-DD` for a date and `HH:MM` for a time, or '' for none */
export type DateProps = Field & Value & { min?: string; max?: string; required?: boolean };

export const componentOf = { date: 'DateField', time: 'TimeField' } as const;

const forms = {
  date: { said: 'YYYY-MM-DD', pattern: /^(\d{4})-(\d{2})-(\d{2})$/ },
  time: { said: 'HH:MM', pattern: /^(\d{2}):(\d{2})$/ },
};

const numbersOf = (kind: Kind, text: string): number[] => (forms[kind].pattern.exec(text) ?? []).slice(1).map(Number);

/** whether a text is in the form and a real date or time; '' is not */
export function isValid(kind: Kind, text: string): boolean {
  const [first, second, third] = numbersOf(kind, text);
  if (first === undefined) return false;
  if (kind === 'time') return first < 24 && second < 60;

  // asked of UTC, which skips no day; `Date.UTC` takes the year 99 for 1999
  const date = new Date(0);
  date.setUTCFullYear(first, second - 1, third);

  return first > 0 && date.getUTCMonth() === second - 1 && date.getUTCDate() === third;
}

/** throws on a `value`, `min` or `max` that is not in the form, and on a `min` after `max`; '' passes for each */
export function assertRange(kind: Kind, { value, min, max }: { value: string; min?: string; max?: string }): void {
  for (const [prop, text] of Object.entries({ value, min, max })) {
    if (text && !isValid(kind, text)) throw new Error(`${componentOf[kind]}: ${prop} must be ${forms[kind].said}`);
  }
  // the order of the texts is that of the days and the times, because every part has all its digits
  if (min && max && min > max) throw new Error(`${componentOf[kind]}: min is after max`);
}

/**
 * The moment that stands for a text. A date is a minute past noon of its day in the device's time zone, so that no change
 * of its clocks moves it to another; a time is on the second day of 1970 in UTC, whose clocks never change. Neither is ever
 * 0 ms, which datetimepicker's iOS code takes for no date and for no bound: midnight on the first day of 1970 is, and so
 * is noon on that day where the clocks were 12 hours ahead, as in New Zealand.
 */
export function toDate(kind: Kind, text: string): Date {
  const [first, second, third] = numbersOf(kind, text);
  if (kind === 'time') return new Date(Date.UTC(1970, 0, 2, first, second));

  const date = new Date(1970, 0, 1, 12, 1);
  // the constructor takes the year 99 for 1999
  date.setFullYear(first, second - 1, third);

  return date;
}

const digits = (part: number, length = 2): string => String(part).padStart(length, '0');

export function fromDate(kind: Kind, date: Date): string {
  if (kind === 'time') return `${digits(date.getUTCHours())}:${digits(date.getUTCMinutes())}`;

  return `${digits(date.getFullYear(), 4)}-${digits(date.getMonth() + 1)}-${digits(date.getDate())}`;
}

export function clamp(text: string, min?: string, max?: string): string {
  if (min && text < min) return min;
  if (max && text > max) return max;

  return text;
}

/** where the picker of a field opens, which is what "Done" sends when nothing is turned */
export function opensOn(kind: Kind, value: string, now: Date, min?: string, max?: string): string {
  const start = kind === 'date' ? fromDate(kind, now) : '12:00';

  return clamp(value || start, min, max);
}
