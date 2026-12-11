import * as SecureStore from 'expo-secure-store';
import type { Session } from './types';

const KEY = 'tenure.session';

/**
 * The session is kept in the platform keystore, not in AsyncStorage: the
 * refresh token is a bearer credential and survives a restart.
 */
let cached: Session | null = null;

export async function loadSession(): Promise<Session | null> {
  if (cached) return cached;
  const raw = await SecureStore.getItemAsync(KEY);
  if (!raw) return null;
  try {
    cached = JSON.parse(raw) as Session;
    return cached;
  } catch {
    await SecureStore.deleteItemAsync(KEY);
    return null;
  }
}

export async function saveSession(session: Session): Promise<void> {
  cached = session;
  await SecureStore.setItemAsync(KEY, JSON.stringify(session));
}

export async function clearSession(): Promise<void> {
  cached = null;
  await SecureStore.deleteItemAsync(KEY);
}

export function currentSession(): Session | null {
  return cached;
}

export function currentRefreshToken(): string | null {
  return cached?.refresh_token ?? null;
}

export function updateAccessToken(accessToken: string, accessExpiresAt: string): void {
  if (!cached) return;
  cached = { ...cached, access_token: accessToken, access_expires_at: accessExpiresAt };
  void SecureStore.setItemAsync(KEY, JSON.stringify(cached));
}
