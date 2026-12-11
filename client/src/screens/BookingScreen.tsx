import { useEffect, useState } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Screen } from '../components/Screen';
import { ActionButton, Field, Hairline, Label, Pill } from '../components/primitives';
import type { RootStackParamList } from '../navigation/types';
import { useAppDispatch, useAppSelector } from '../store';
import { cancelBooking, confirmBooking } from '../store/bookingsSlice';
import { countdown, isCancellable, windowLabel } from '../lib/time';
import { color, font, space } from '../theme/tokens';

type Props = NativeStackScreenProps<RootStackParamList, 'Booking'>;

export function BookingScreen({ route, navigation }: Props) {
  const { bookingId } = route.params;
  const dispatch = useAppDispatch();
  const booking = useAppSelector((state) => state.bookings.items.find((b) => b.id === bookingId));
  const resource = useAppSelector((state) =>
    state.resources.items.find((r) => r.id === booking?.resource_id),
  );

  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(timer);
  }, []);

  if (!booking) {
    return (
      <Screen context="booking" title="Not found">
        <Text style={styles.muted}>This booking is not in the local list.</Text>
      </Screen>
    );
  }

  const remaining = booking.hold_expires_at ? countdown(booking.hold_expires_at, now) : null;
  const pending = booking.status === 'pending';
  const live = booking.status === 'pending' || booking.status === 'confirmed';

  return (
    <Screen context={resource?.name ?? 'resource'} title={windowLabel(booking.starts_at, booking.ends_at)}>
      <ScrollView contentContainerStyle={styles.content}>
        <View>
          <Field
            label="Status"
            value={
              <Pill
                text={booking.status}
                tone={booking.status === 'confirmed' ? 'live' : pending ? 'warn' : 'done'}
              />
            }
          />
          <Hairline />
          <Field label="Starts" value={new Date(booking.starts_at).toLocaleString()} mono />
          <Hairline />
          <Field label="Ends" value={new Date(booking.ends_at).toLocaleString()} mono />
          <Hairline />
          {pending ? (
            <>
              <Field
                label="Hold expires in"
                value={remaining ?? 'expired'}
                mono
              />
              <Hairline />
            </>
          ) : null}
          {booking.cancellable_until ? (
            <>
              <Field
                label="Cancellable"
                value={
                  isCancellable(booking.cancellable_until, now)
                    ? `until ${new Date(booking.cancellable_until).toLocaleString()}`
                    : 'window closed'
                }
                mono
              />
              <Hairline />
            </>
          ) : null}
          {booking.cancellation_reason ? (
            <>
              <Field label="Reason" value={booking.cancellation_reason} />
              <Hairline />
            </>
          ) : null}
        </View>

        <View style={styles.actions}>
          {pending && remaining ? (
            <ActionButton
              title="Confirm booking"
              onPress={() => {
                void dispatch(confirmBooking(booking.id));
              }}
            />
          ) : null}
          {live ? (
            <ActionButton
              title={pending ? 'Release hold' : 'Cancel booking'}
              kind="danger"
              onPress={() => {
                void dispatch(cancelBooking({ id: booking.id, reason: 'cancelled in app' }));
              }}
            />
          ) : null}
          <ActionButton
            title="Back to bookings"
            kind="ghost"
            onPress={() => navigation.navigate('Bookings')}
          />
        </View>

        {pending && !remaining ? (
          <Text style={styles.muted}>
            The hold lapsed. The slot is free for someone else; start a new booking.
          </Text>
        ) : null}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { padding: space.lg, paddingBottom: space.xxl, gap: space.xl },
  actions: { gap: space.sm },
  muted: { color: color.inkMuted, fontSize: font.body, padding: space.lg },
});
