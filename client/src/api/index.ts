import { ApiClient } from './client';
import {
  clearSession,
  currentRefreshToken,
  currentSession,
  saveSession,
} from './session';

/**
 * The API base URL is build-time configuration. On a device, localhost is the
 * device, so point this at the machine running the API.
 */
export const API_BASE_URL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

let unauthenticatedHandler: (() => void) | null = null;

/** Lets the store react when a session cannot be renewed. */
export function setUnauthenticatedHandler(handler: (() => void) | null): void {
  unauthenticatedHandler = handler;
}

export const api = new ApiClient(API_BASE_URL, {
  accessToken: () => currentSession()?.access_token ?? null,
  refresh: async () => {
    const token = currentRefreshToken();
    if (!token) return false;
    try {
      const session = await api.refresh(token);
      await saveSession(session);
      return true;
    } catch {
      await clearSession();
      return false;
    }
  },
  onUnauthenticated: () => {
    void clearSession();
    unauthenticatedHandler?.();
  },
});
