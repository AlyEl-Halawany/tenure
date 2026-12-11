import type {
  ApiErrorBody,
  AuditEvent,
  Booking,
  Notification,
  Resource,
  ResourceKind,
  Session,
  User,
  WaitlistEntry,
} from './types';

/** ApiError carries the API's stable error code so screens can branch on it. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly field?: string;

  constructor(status: number, code: string, message: string, field?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.field = field;
  }

  /** The slot was taken by someone else. Expected, not exceptional. */
  get isSlotTaken(): boolean {
    return this.code === 'slot_taken';
  }

  /** Nothing overlaps the window, so the caller should book instead. */
  get isSlotAvailable(): boolean {
    return this.code === 'slot_available';
  }
}

type SessionAccess = {
  accessToken: () => string | null;
  refresh: () => Promise<boolean>;
  onUnauthenticated: () => void;
};

type RequestInitLite = {
  method: 'GET' | 'POST' | 'DELETE';
  path: string;
  body?: unknown;
  auth?: boolean;
  retryOnUnauthorised?: boolean;
};

/**
 * A thin typed client over the API. It is generated-adjacent: every payload
 * type comes from src/api/schema.ts, which is produced from api/openapi.yaml,
 * so a change to the specification breaks the build here rather than in
 * production.
 */
export class ApiClient {
  constructor(
    private readonly baseUrl: string,
    private readonly access: SessionAccess,
  ) {}

  private async send<T>(init: RequestInitLite): Promise<T> {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (init.body !== undefined) headers['Content-Type'] = 'application/json';
    const token = init.auth === false ? null : this.access.accessToken();
    if (token) headers.Authorization = `Bearer ${token}`;

    const response = await fetch(`${this.baseUrl}${init.path}`, {
      method: init.method,
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
    });

    if (response.status === 204) return undefined as T;

    const text = await response.text();
    const parsed = text ? (JSON.parse(text) as unknown) : undefined;

    if (!response.ok) {
      const body = parsed as ApiErrorBody | undefined;
      const error = new ApiError(
        response.status,
        body?.error?.code ?? 'unknown',
        body?.error?.message ?? 'The request failed.',
        body?.error?.field,
      );
      const expired = error.code === 'session_expired' || error.code === 'invalid_token';
      if (response.status === 401 && init.auth !== false && init.retryOnUnauthorised !== false) {
        if (expired) {
          const refreshed = await this.access.refresh();
          if (refreshed) {
            return this.send<T>({ ...init, retryOnUnauthorised: false });
          }
        }
        this.access.onUnauthenticated();
      }
      throw error;
    }
    return parsed as T;
  }

  register(input: { email: string; display_name: string; password: string }): Promise<Session> {
    return this.send({ method: 'POST', path: '/v1/auth/register', body: input, auth: false });
  }

  login(input: { email: string; password: string }): Promise<Session> {
    return this.send({ method: 'POST', path: '/v1/auth/login', body: input, auth: false });
  }

  refresh(refreshToken: string): Promise<Session> {
    return this.send({
      method: 'POST',
      path: '/v1/auth/refresh',
      body: { refresh_token: refreshToken },
      auth: false,
    });
  }

  logout(refreshToken: string): Promise<void> {
    return this.send({
      method: 'POST',
      path: '/v1/auth/logout',
      body: { refresh_token: refreshToken },
      auth: false,
    });
  }

  me(): Promise<User> {
    return this.send({ method: 'GET', path: '/v1/me' });
  }

  listResources(kind?: ResourceKind): Promise<{ resources: Resource[] }> {
    const query = kind ? `?kind=${encodeURIComponent(kind)}` : '';
    return this.send({ method: 'GET', path: `/v1/resources${query}` });
  }

  getResource(id: string): Promise<Resource> {
    return this.send({ method: 'GET', path: `/v1/resources/${id}` });
  }

  createHold(input: { resource_id: string; starts_at: string; ends_at: string }): Promise<Booking> {
    return this.send({ method: 'POST', path: '/v1/bookings', body: input });
  }

  confirmBooking(id: string): Promise<Booking> {
    return this.send({ method: 'POST', path: `/v1/bookings/${id}/confirm` });
  }

  cancelBooking(id: string, reason?: string): Promise<Booking> {
    return this.send({ method: 'POST', path: `/v1/bookings/${id}/cancel`, body: { reason } });
  }

  listBookings(from?: string): Promise<{ bookings: Booking[] }> {
    const query = from ? `?from=${encodeURIComponent(from)}` : '';
    return this.send({ method: 'GET', path: `/v1/bookings${query}` });
  }

  bookingAudit(id: string): Promise<{ events: AuditEvent[] }> {
    return this.send({ method: 'GET', path: `/v1/bookings/${id}/audit` });
  }

  joinWaitlist(input: {
    resource_id: string;
    starts_at: string;
    ends_at: string;
    expires_at?: string;
  }): Promise<WaitlistEntry> {
    return this.send({ method: 'POST', path: '/v1/waitlist', body: input });
  }

  listWaitlist(): Promise<{ entries: WaitlistEntry[] }> {
    return this.send({ method: 'GET', path: '/v1/waitlist' });
  }

  cancelWaitlist(id: string): Promise<WaitlistEntry> {
    return this.send({ method: 'DELETE', path: `/v1/waitlist/${id}` });
  }

  registerDevice(token: string, platform: 'ios' | 'android'): Promise<void> {
    return this.send({ method: 'POST', path: '/v1/devices', body: { token, platform } });
  }

  listNotifications(): Promise<{ notifications: Notification[] }> {
    return this.send({ method: 'GET', path: '/v1/notifications' });
  }
}
