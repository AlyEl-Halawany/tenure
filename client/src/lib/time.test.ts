import { countdown, durationLabel, isCancellable, windowLabel } from './time';

describe('durationLabel', () => {
  it('renders minutes under an hour', () => {
    expect(durationLabel(45)).toBe('45m');
  });

  it('renders whole hours without a minute part', () => {
    expect(durationLabel(120)).toBe('2h');
  });

  it('renders hours and minutes', () => {
    expect(durationLabel(90)).toBe('1h 30m');
  });
});

describe('countdown', () => {
  const now = new Date('2026-06-01T10:00:00Z');

  it('counts down to the instant', () => {
    expect(countdown('2026-06-01T10:14:30Z', now)).toBe('14:30');
  });

  it('returns null once the instant has passed', () => {
    expect(countdown('2026-06-01T09:59:59Z', now)).toBeNull();
  });
});

describe('isCancellable', () => {
  const now = new Date('2026-06-01T10:00:00Z');

  it('is true before the window closes', () => {
    expect(isCancellable('2026-06-01T10:00:01Z', now)).toBe(true);
  });

  it('is false at and after the boundary', () => {
    expect(isCancellable('2026-06-01T10:00:00Z', now)).toBe(false);
  });

  it('is false when the API sends no deadline', () => {
    expect(isCancellable(null, now)).toBe(false);
  });
});

describe('windowLabel', () => {
  it('renders both ends in local clock time', () => {
    const label = windowLabel('2026-06-01T10:00:00Z', '2026-06-01T11:30:00Z');
    expect(label).toMatch(/^\d{2}:\d{2} - \d{2}:\d{2}$/);
  });
});
