import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { color, font, space } from '../theme/tokens';
import { Hairline } from './primitives';

/**
 * The frame every screen sits in: a hairline command bar with a small
 * upper-case context line, then the content. No navigation chrome, no cards.
 */
export function Screen({
  context,
  title,
  right,
  children,
}: {
  context: string;
  title: string;
  right?: ReactNode;
  children: ReactNode;
}) {
  return (
    <SafeAreaView style={styles.safe} edges={['top', 'left', 'right']}>
      <View style={styles.bar}>
        <View style={styles.barText}>
          <Text style={styles.context}>{context}</Text>
          <Text style={styles.title} numberOfLines={1}>
            {title}
          </Text>
        </View>
        {right ? <View>{right}</View> : null}
      </View>
      <Hairline strong />
      <View style={styles.body}>{children}</View>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.base },
  bar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: space.lg,
    paddingVertical: space.md,
    gap: space.md,
  },
  barText: { flexShrink: 1 },
  context: {
    color: color.inkFaint,
    fontSize: font.label,
    letterSpacing: 1.6,
    textTransform: 'uppercase',
  },
  title: {
    color: color.ink,
    fontSize: font.title,
    fontWeight: '600',
    marginTop: 2,
  },
  body: { flex: 1 },
});
