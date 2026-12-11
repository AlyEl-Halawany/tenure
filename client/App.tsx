import { useEffect } from 'react';
import { NavigationContainer, DarkTheme } from '@react-navigation/native';
import { Provider } from 'react-redux';
import { StatusBar } from 'expo-status-bar';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import * as Notifications from 'expo-notifications';
import { RootNavigator } from './src/navigation/RootNavigator';
import { store, useAppDispatch, useAppSelector } from './src/store';
import { bootstrap, sessionExpired } from './src/store/authSlice';
import { loadBookings } from './src/store/bookingsSlice';
import { loadResources } from './src/store/resourcesSlice';
import { loadWaitlist } from './src/store/waitlistSlice';
import { setUnauthenticatedHandler } from './src/api';
import { configureForegroundPresentation, registerForPush } from './src/notifications/register';
import { color } from './src/theme/tokens';

const theme = {
  ...DarkTheme,
  colors: {
    ...DarkTheme.colors,
    background: color.base,
    card: color.surface,
    text: color.ink,
    border: color.hairline,
    primary: color.accent,
  },
};

function Shell() {
  const dispatch = useAppDispatch();
  const status = useAppSelector((state) => state.auth.status);

  useEffect(() => {
    configureForegroundPresentation();
    setUnauthenticatedHandler(() => dispatch(sessionExpired()));
    void dispatch(bootstrap());
  }, [dispatch]);

  useEffect(() => {
    if (status !== 'authenticated') return;
    void dispatch(loadResources());
    void dispatch(loadBookings());
    void dispatch(loadWaitlist());
    void registerForPush().catch(() => {
      // Push is optional; the inbox covers the same information.
    });
  }, [dispatch, status]);

  useEffect(() => {
    const subscription = Notifications.addNotificationReceivedListener(() => {
      void dispatch(loadBookings());
      void dispatch(loadWaitlist());
    });
    return () => subscription.remove();
  }, [dispatch]);

  return (
    <NavigationContainer theme={theme}>
      <StatusBar style="light" />
      <RootNavigator />
    </NavigationContainer>
  );
}

export default function App() {
  return (
    <Provider store={store}>
      <SafeAreaProvider>
        <Shell />
      </SafeAreaProvider>
    </Provider>
  );
}
