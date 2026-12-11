import { useEffect } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, Text, View } from 'react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Screen } from '../components/Screen';
import { ActionButton, Label, Pill, Row } from '../components/primitives';
import type { RootStackParamList } from '../navigation/types';
import { useAppDispatch, useAppSelector } from '../store';
import { leaveWaitlist, loadWaitlist } from '../store/waitlistSlice';
import { windowLabel } from '../lib/time';
import { color, font, space } from '../theme/tokens';

type Props = NativeStackScreenProps<RootStackParamList, 'Waitlist'>;

export function WaitlistScreen({ navigation }: Props) {
  const dispatch = useAppDispatch();
  const { entries, loading, error } = useAppSelector((state) => state.waitlist);
  const resources = useAppSelector((state) => state.resources.items);

  useEffect(() => {
    void dispatch(loadWaitlist());
  }, [dispatch]);

  return (
    <Screen context="queue" title="Waitlist">
      {loading && entries.length === 0 ? <ActivityIndicator color={color.accent} /> : null}
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <FlatList
        data={entries}
        keyExtractor={(item) => item.id}
        contentContainerStyle={styles.list}
        renderItem={({ item }) => {
          const resource = resources.find((candidate) => candidate.id === item.resource_id);
          return (
            <Row
              onPress={
                item.promoted_booking_id
                  ? () => navigation.navigate('Booking', { bookingId: item.promoted_booking_id as string })
                  : undefined
              }
            >
              <View style={styles.head}>
                <Text style={styles.time}>{windowLabel(item.starts_at, item.ends_at)}</Text>
                <Pill
                  text={item.status}
                  tone={item.status === 'promoted' ? 'live' : item.status === 'waiting' ? 'warn' : 'done'}
                />
              </View>
              <View style={styles.meta}>
                <Label>{resource ? resource.name : item.resource_id.slice(0, 8)}</Label>
                {item.status === 'waiting' ? (
                  <ActionButton
                    title="Withdraw"
                    kind="ghost"
                    onPress={() => {
                      void dispatch(leaveWaitlist(item.id));
                    }}
                  />
                ) : null}
              </View>
            </Row>
          );
        }}
        ListEmptyComponent={loading ? undefined : <Text style={styles.empty}>Not queued for anything.</Text>}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  list: { paddingHorizontal: space.lg, paddingBottom: space.xxl },
  head: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  time: { color: color.ink, fontSize: font.body + 2, fontFamily: font.mono },
  meta: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', marginTop: space.xs },
  empty: { color: color.inkMuted, paddingTop: space.xl },
  error: { color: color.danger, paddingHorizontal: space.lg },
});
