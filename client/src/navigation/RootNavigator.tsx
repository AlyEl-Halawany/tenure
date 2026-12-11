import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { SignInScreen } from '../screens/SignInScreen';
import { ResourceListScreen } from '../screens/ResourceListScreen';
import { ResourceScreen } from '../screens/ResourceScreen';
import { BookingScreen } from '../screens/BookingScreen';
import { BookingsScreen } from '../screens/BookingsScreen';
import { WaitlistScreen } from '../screens/WaitlistScreen';
import { useAppSelector } from '../store';
import type { RootStackParamList } from './types';
import { color } from '../theme/tokens';

const Stack = createNativeStackNavigator<RootStackParamList>();

export function RootNavigator() {
  const status = useAppSelector((state) => state.auth.status);

  return (
    <Stack.Navigator
      screenOptions={{
        headerShown: false,
        contentStyle: { backgroundColor: color.base },
        animation: 'fade',
      }}
    >
      {status === 'authenticated' ? (
        <>
          <Stack.Screen name="Resources" component={ResourceListScreen} />
          <Stack.Screen name="Resource" component={ResourceScreen} />
          <Stack.Screen name="Booking" component={BookingScreen} />
          <Stack.Screen name="Bookings" component={BookingsScreen} />
          <Stack.Screen name="Waitlist" component={WaitlistScreen} />
        </>
      ) : (
        <Stack.Screen name="SignIn" component={SignInScreen} />
      )}
    </Stack.Navigator>
  );
}
