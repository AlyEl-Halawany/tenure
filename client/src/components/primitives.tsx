import type { ReactNode } from 'react';
import {
  Pressable,
  StyleSheet,
  Text,
  View,
  type StyleProp,
  type ViewStyle,
} from 'react-native';
import { color, font, radius, space } from '../theme/tokens';

export function Label({ children }: { children: ReactNode }) {
  return <Text style={styles.label}>{children}</Text>;
}

export function Value({ children, mono }: { children: ReactNode; mono?: boolean }) {
  return <Text style={[styles.value, mono ? styles.mono : null]}>{children}</Text>;
}

export function Hairline({ strong }: { strong?: boolean }) {
  return (
    <View
      style={{
        height: 1,
        backgroundColor: strong ? color.hairlineStrong : color.hairline,
      }}
    />
  );
}

export function Field({
  label,
  value,
  mono,
  trailing,
}: {
  label: string;
  value: ReactNode;
  mono?: boolean;
  trailing?: ReactNode;
}) {
  return (
    <View style={styles.field}>
      <Label>{label}</Label>
      <View style={styles.fieldRight}>
        <Value mono={mono}>{value}</Value>
        {trailing}
      </View>
    </View>
  );
}

export function Pill({ text, tone }: { text: string; tone: 'live' | 'done' | 'warn' }) {
  const toneColor =
    tone === 'live' ? color.accent : tone === 'warn' ? color.warn : color.inkMuted;
  return (
    <View style={[styles.pill, { borderColor: toneColor }]}>
      <Text style={[styles.pillText, { color: toneColor }]}>{text}</Text>
    </View>
  );
}

export function ActionButton({
  title,
  onPress,
  kind = 'primary',
  disabled,
}: {
  title: string;
  onPress: () => void;
  kind?: 'primary' | 'ghost' | 'danger';
  disabled?: boolean;
}) {
  const palette =
    kind === 'primary'
      ? { background: color.accent, text: color.base, border: color.accent }
      : kind === 'danger'
        ? { background: 'transparent', text: color.danger, border: color.danger }
        : { background: 'transparent', text: color.ink, border: color.hairlineStrong };

  return (
    <Pressable
      accessibilityRole="button"
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        {
          backgroundColor: palette.background,
          borderColor: palette.border,
          opacity: disabled ? 0.4 : pressed ? 0.7 : 1,
        },
      ]}
    >
      <Text style={[styles.buttonText, { color: palette.text }]}>{title}</Text>
    </Pressable>
  );
}

export function Row({
  onPress,
  children,
  style,
}: {
  onPress?: () => void;
  children: ReactNode;
  style?: StyleProp<ViewStyle>;
}) {
  if (!onPress) {
    return <View style={[styles.row, style]}>{children}</View>;
  }
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [styles.row, style, pressed ? { backgroundColor: color.raised } : null]}
    >
      {children}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  label: {
    color: color.inkFaint,
    fontSize: font.label,
    letterSpacing: 1.2,
    textTransform: 'uppercase',
  },
  value: {
    color: color.ink,
    fontSize: font.body,
  },
  mono: {
    fontFamily: font.mono,
    letterSpacing: 0.4,
  },
  field: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    paddingVertical: space.md,
  },
  fieldRight: {
    flexDirection: 'row',
    alignItems: 'baseline',
    gap: space.sm,
    flexShrink: 1,
  },
  pill: {
    borderWidth: 1,
    borderRadius: radius.hair,
    paddingHorizontal: space.sm,
    paddingVertical: 2,
  },
  pillText: {
    fontSize: 10,
    letterSpacing: 1,
    textTransform: 'uppercase',
  },
  button: {
    borderWidth: 1,
    borderRadius: radius.hair,
    paddingVertical: space.md,
    paddingHorizontal: space.lg,
    alignItems: 'center',
  },
  buttonText: {
    fontSize: 12,
    letterSpacing: 1.4,
    textTransform: 'uppercase',
    fontWeight: '600',
  },
  row: {
    paddingVertical: space.md,
    borderBottomWidth: 1,
    borderBottomColor: color.hairline,
  },
});
