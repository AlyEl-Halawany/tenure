import { Platform } from 'react-native';

/**
 * A dense, dark surface: no cards, no shadows, no rounded corners. Structure
 * comes from hairlines and from spacing, and every label is small and
 * upper-case so the data is what the eye lands on first.
 */
export const color = {
  base: '#08090A',
  surface: '#101113',
  raised: '#16181B',
  hairline: '#232629',
  hairlineStrong: '#31353A',
  ink: '#ECEDEF',
  inkMuted: '#9AA0A6',
  inkFaint: '#6B7176',
  accent: '#C6F24E',
  accentDim: '#8FA93A',
  warn: '#F2B54E',
  danger: '#F26D6D',
  info: '#7FC9F2',
} as const;

export const space = {
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 24,
  xxl: 32,
} as const;

export const radius = { none: 0, hair: 2 } as const;

export const font = {
  mono: Platform.select({ ios: 'Menlo', android: 'monospace', default: 'monospace' }),
  label: 11,
  body: 14,
  title: 20,
  display: 28,
} as const;

export const hairline = { borderBottomWidth: 1, borderBottomColor: color.hairline } as const;
