import { useEffect } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, Text, View } from 'react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Screen } from '../components/Screen';
import { Label, Pill, Row } from '../components/primitives';
import type { RootStackParamList } from '../navigation/types';
import { useAppDispatch, useAppSelector } from '../store';
import { loadBookings } from '../store/bookingsSlice';
import { windowLabel } from '../lib/time';
import { color, font, space } from '../theme/tokens';

type Props = NativeStackScreenProps<RootStackParamList, 'Bookings'>;

export function BookingsScreen({ navigation }: Props) {
  const dispatch = useAppDispatch();
  const { items, loading, error } = useAppSelector((state) => state.bookings);
  const resources = useAppSelector((state) => state.resources.items);

  useEffect(() => {
    void dispatch(loadBookings());
  }, [dispatch]);

  return (
    <Screen context="schedule" title="My bookings">
      {loading && items.length === 0 ? <ActivityIndicator color={color.accent} /> : null}
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <FlatList
        data={items}
        keyExtractor={(item) => item.id}
        contentContainerStyle={styles.list}
        renderItem={({ item }) => {
          const resource = resources.find((candidate) => candidate.id === item.resource_id);
          return (
            <Row onPress={() => navigation.navigate('Booking', { bookingId: item.id })}>
              <View style={styles.head}>
                <Text style={styles.time}>{windowLabel(item.starts_at, item.ends_at)}</Text>
                <Pill
                  text={item.status}
                  tone={item.status === 'confirmed' ? 'live' : item.status === 'pending' ? 'warn' : 'done'}
                />
              </View>
              <View style={styles.meta}>
                <Label>{resource ? resource.name : item.resource_id.slice(0, 8)}</Label>
                <Text style={styles.date}>
                  {new Date(item.starts_at).toLocaleDateString()}
                </Text>
              </View>
            </Row>
          );
        }}
        ListEmptyComponent={loading ? undefined : <Text style={styles.empty}>Nothing booked.</Text>}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  list: { paddingHorizontal: space.lg, paddingBottom: space.xxl },
  head: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  time: { color: color.ink, fontSize: font.body + 2, fontFamily: font.mono },
  meta: { flexDirection: 'row', justifyContent: 'space-between', marginTop: space.xs },
  date: { color: color.inkMuted, fontSize: 12, fontFamily: font.mono },
  empty: { color: color.inkMuted, paddingTop: space.xl },
  error: { color: color.danger, paddingHorizontal: space.lg },
});
