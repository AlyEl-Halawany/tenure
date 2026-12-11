import { useEffect } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, Text, View } from 'react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Screen } from '../components/Screen';
import { ActionButton, Label, Pill, Row } from '../components/primitives';
import type { RootStackParamList } from '../navigation/types';
import { useAppDispatch, useAppSelector } from '../store';
import { signOut } from '../store/authSlice';
import { loadResources } from '../store/resourcesSlice';
import { color, font, space } from '../theme/tokens';

type Props = NativeStackScreenProps<RootStackParamList, 'Resources'>;

export function ResourceListScreen({ navigation }: Props) {
  const dispatch = useAppDispatch();
  const { items, loading, error } = useAppSelector((state) => state.resources);
  const user = useAppSelector((state) => state.auth.user);

  useEffect(() => {
    void dispatch(loadResources());
  }, [dispatch]);

  return (
    <Screen
      context={user ? user.email : 'Signed in'}
      title="Resources"
      right={
        <ActionButton title="Sign out" kind="ghost" onPress={() => void dispatch(signOut())} />
      }
    >
      <View style={styles.toolbar}>
        <ActionButton
          title="My bookings"
          kind="ghost"
          onPress={() => navigation.navigate('Bookings')}
        />
        <ActionButton
          title="Waitlist"
          kind="ghost"
          onPress={() => navigation.navigate('Waitlist')}
        />
      </View>

      {loading && items.length === 0 ? <ActivityIndicator color={color.accent} /> : null}
      {error ? <Text style={styles.error}>{error}</Text> : null}

      <FlatList
        data={items}
        keyExtractor={(item) => item.id}
        renderItem={({ item }) => (
          <Row onPress={() => navigation.navigate('Resource', { resourceId: item.id, name: item.name })}>
            <View style={styles.rowHead}>
              <Text style={styles.name}>{item.name}</Text>
              <Pill text={item.kind} tone={item.active ? 'live' : 'done'} />
            </View>
            <View style={styles.meta}>
              <Label>{item.location || 'unassigned'}</Label>
              <Text style={styles.metaValue}>
                cap {item.capacity} · hold {Math.round(item.hold_ttl_seconds / 60)}m · cancel{' '}
                {Math.round(item.cancellation_window_seconds / 60)}m
              </Text>
            </View>
          </Row>
        )}
        ListEmptyComponent={
          loading ? undefined : <Text style={styles.empty}>No resources yet.</Text>
        }
        contentContainerStyle={styles.list}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  toolbar: {
    flexDirection: 'row',
    gap: space.sm,
    paddingHorizontal: space.lg,
    paddingVertical: space.md,
  },
  list: { paddingHorizontal: space.lg, paddingBottom: space.xxl },
  rowHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  name: { color: color.ink, fontSize: font.body + 2, fontWeight: '600' },
  meta: { marginTop: space.xs, gap: 2 },
  metaValue: { color: color.inkMuted, fontSize: 12, fontFamily: font.mono },
  empty: { color: color.inkMuted, paddingTop: space.xl },
  error: { color: color.danger, paddingHorizontal: space.lg, paddingBottom: space.sm },
});
