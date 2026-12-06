// Calendar dates stay in UTC for arithmetic only. They are date strings in the
// report's configured timezone, never instants in the browser's local timezone.
export function calendarDate(value: string): Date {
  return new Date(`${value}T12:00:00Z`);
}

export function dateString(date: Date): string {
  return date.toISOString().slice(0, 10);
}

export function addDays(value: string, amount: number): string {
  const date = calendarDate(value);
  date.setUTCDate(date.getUTCDate() + amount);
  return dateString(date);
}

export function addMonths(value: string, amount: number): string {
  const date = calendarDate(value);
  const day = date.getUTCDate();
  date.setUTCDate(1);
  date.setUTCMonth(date.getUTCMonth() + amount);
  const end = new Date(date.getTime());
  end.setUTCMonth(end.getUTCMonth() + 1, 0);
  date.setUTCDate(Math.min(day, end.getUTCDate()));
  return dateString(date);
}

export function clampDate(value: string, min?: string, max?: string): string {
  return max && value > max ? max : min && value < min ? min : value;
}

export function calendarDays(month: string): string[] {
  const first = `${month.slice(0, 7)}-01`;
  const start = addDays(first, -calendarDate(first).getUTCDay());
  return Array.from({ length: 42 }, (_, index) => addDays(start, index));
}

export function isDateAvailable(value: string, min?: string, max?: string) {
  return (!min || value >= min) && (!max || value <= max);
}

export interface DateRange {
  start: string;
  end: string;
}

export function orderedRange(first: string, second: string): DateRange {
  return first <= second
    ? { start: first, end: second }
    : { start: second, end: first };
}

export function rangeDays(start: string, end: string): number {
  return (
    Math.round(
      (calendarDate(end).getTime() - calendarDate(start).getTime()) /
        86_400_000,
    ) + 1
  );
}
