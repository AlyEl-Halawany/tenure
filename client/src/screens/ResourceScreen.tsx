import { useMemo, useState } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Screen } from '../components/Screen';
import { ActionButton, Field, Hairline, Label, Row } from '../components/primitives';
import type { RootStackParamList } from '../navigation/types';
import { useAppDispatch, useAppSelector } from '../store';
import { clearConflict, holdSlot } from '../store/bookingsSlice';
import { joinWaitlist } from '../store/waitlistSlice';
import { addDays, addMinutes, atTime, dayLabel, durationLabel, startOfDay } from '../lib/time';
import { color, font, space } from '../theme/tokens';

type Props = NativeStackScreenProps<RootStackParamList, 'Resource'>;

const OPEN_HOUR = 9;
const DURATIONS = [30, 60, 90, 120];

export function ResourceScreen({ route, navigation }: Props) {
  const { resourceId, name } = route.params;
  const dispatch = useAppDispatch();
  const resource = useAppSelector((state) => state.resources.items.find((r) => r.id === resourceId));
  const { busy, lastConflict } = useAppSelector((state) => state.bookings);

  const days = useMemo(() => {
    const base = startOfDay(new Date());
    return Array.from({ length: 7 }, (_, index) => addDays(base, index));
  }, []);

  const [dayIndex, setDayIndex] = useState(0);
  const [hour, setHour] = useState(OPEN_HOUR);
  const [duration, setDuration] = useState(60);

  const start = atTime(days[dayIndex] ?? new Date(), hour, 0);
  const end = addMinutes(start, duration);

  const hold = () => {
    dispatch(clearConflict());
    void dispatch(
      holdSlot({ resourceId, startsAt: start.toISOString(), endsAt: end.toISOString() }),
    )
      .unwrap()
      .then((booking) => navigation.navigate('Booking', { bookingId: booking.id }))
      .catch(() => {
        // The refusal is already in the store; the screen offers the waitlist.
      });
  };

  const queue = () => {
    void dispatch(
      joinWaitlist({ resourceId, startsAt: start.toISOString(), endsAt: end.toISOString() }),
    );
  };

  return (
    <Screen context={resource ? resource.kind : 'resource'} title={name}>
      <ScrollView contentContainerStyle={styles.content}>
        {resource ? (
          <View>
            <Field label="Location" value={resource.location || 'unassigned'} />
            <Hairline />
            <Field label="Capacity" value={String(resource.capacity)} mono />
            <Hairline />
            <Field
              label="Hold TTL"
              value={`${Math.round(resource.hold_ttl_seconds / 60)} min`}
              mono
            />
            <Hairline />
            <Field
              label="Cancellation"
              value={`${Math.round(resource.cancellation_window_seconds / 60)} min before start`}
              mono
            />
            <Hairline />
            <Field
              label="Max duration"
              value={durationLabel(Math.round(resource.max_booking_seconds / 60))}
              mono
            />
            <Hairline />
          </View>
        ) : null}

        <View style={styles.section}>
          <Label>Day</Label>
          <View style={styles.chips}>
            {days.map((day, index) => (
              <Row
                key={day.toISOString()}
                onPress={() => setDayIndex(index)}
                style={[
                  styles.chip,
                  index === dayIndex ? { borderColor: color.accent } : null,
                ]}
              >
                <Text
                  style={[
                    styles.chipText,
                    { color: index === dayIndex ? color.accent : color.inkMuted },
                  ]}
                >
                  {dayLabel(day)}
                </Text>
              </Row>
            ))}
          </View>
        </View>

        <View style={styles.section}>
          <Label>Start</Label>
          <View style={styles.chips}>
            {[9, 10, 11, 12, 13, 14, 15, 16, 17].map((value) => (
              <Row
                key={value}
                onPress={() => setHour(value)}
                style={[styles.chip, value === hour ? { borderColor: color.accent } : null]}
              >
                <Text
                  style={[
                    styles.chipText,
                    { color: value === hour ? color.accent : color.inkMuted },
                  ]}
                >
                  {String(value).padStart(2, '0')}:00
                </Text>
              </Row>
            ))}
          </View>
        </View>

        <View style={styles.section}>
          <Label>Duration</Label>
          <View style={styles.chips}>
            {DURATIONS.map((value) => (
              <Row
                key={value}
                onPress={() => setDuration(value)}
                style={[styles.chip, value === duration ? { borderColor: color.accent } : null]}
              >
                <Text
                  style={[
                    styles.chipText,
                    { color: value === duration ? color.accent : color.inkMuted },
                  ]}
                >
                  {durationLabel(value)}
                </Text>
              </Row>
            ))}
          </View>
        </View>

        <View style={styles.summary}>
          <Field
            label="Window"
            value={`${dayLabel(start)} ${String(hour).padStart(2, '0')}:00 - ${durationLabel(duration)}`}
            mono
          />
        </View>

        {lastConflict ? (
          <View style={styles.conflict}>
            <Text style={styles.conflictText}>{lastConflict.message}</Text>
            {lastConflict.code === 'slot_taken' ? (
              <ActionButton title="Join the waitlist" onPress={queue} />
            ) : null}
          </View>
        ) : (
          <ActionButton title="Hold this slot" onPress={hold} disabled={busy} />
        )}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { padding: space.lg, paddingBottom: space.xxl, gap: space.lg },
  section: { gap: space.sm },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  chip: {
    borderWidth: 1,
    borderColor: color.hairline,
    paddingHorizontal: space.md,
    paddingVertical: space.sm,
    borderBottomWidth: 1,
  },
  chipText: { fontFamily: font.mono, fontSize: 12 },
  summary: { borderTopWidth: 1, borderTopColor: color.hairline },
  conflict: { gap: space.md },
  conflictText: { color: color.warn, fontSize: font.body },
});
