/**
 * Time formatting for the booking surfaces. Everything is computed in the
 * device's local zone; the API speaks RFC 3339 and never sends a local time.
 */

export function startOfDay(date: Date): Date {
  const copy = new Date(date);
  copy.setHours(0, 0, 0, 0);
  return copy;
}

export function addDays(date: Date, days: number): Date {
  const copy = new Date(date);
  copy.setDate(copy.getDate() + days);
  return copy;
}

export function atTime(day: Date, hours: number, minutes: number): Date {
  const copy = new Date(day);
  copy.setHours(hours, minutes, 0, 0);
  return copy;
}

export function addMinutes(date: Date, minutes: number): Date {
  return new Date(date.getTime() + minutes * 60_000);
}

const dayNames = ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'];

/** "TUE 14" for a day chip. */
export function dayLabel(date: Date): string {
  return `${dayNames[date.getDay()]} ${String(date.getDate()).padStart(2, '0')}`;
}

/** "14:30" in 24-hour form, which is what a booking grid wants. */
export function clockLabel(date: Date): string {
  const hours = String(date.getHours()).padStart(2, '0');
  const minutes = String(date.getMinutes()).padStart(2, '0');
  return `${hours}:${minutes}`;
}

/** "14:30 - 15:30" for a window. */
export function windowLabel(startISO: string, endISO: string): string {
  const start = new Date(startISO);
  const end = new Date(endISO);
  return `${clockLabel(start)} - ${clockLabel(end)}`;
}

/** "1h 30m", "45m", "2h". */
export function durationLabel(minutes: number): string {
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0 ? `${hours}h` : `${hours}h ${rest}m`;
}

/** Counts down to an ISO instant; returns null once it has passed. */
export function countdown(expiresAtISO: string, now: Date = new Date()): string | null {
  const remaining = new Date(expiresAtISO).getTime() - now.getTime();
  if (remaining <= 0) return null;
  const totalSeconds = Math.floor(remaining / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
}

/** True when the instant is inside the cancellation window. */
export function isCancellable(cancellableUntilISO: string | null | undefined, now: Date = new Date()): boolean {
  if (!cancellableUntilISO) return false;
  return now.getTime() < new Date(cancellableUntilISO).getTime();
}
