import { ApiClient, ApiError } from './client';

type Call = { url: string; init: RequestInit };

function clientWith(handler: (call: Call) => Response, overrides: Partial<{
  accessToken: () => string | null;
  refresh: () => Promise<boolean>;
}> = {}) {
  const calls: Call[] = [];
  const fetchMock = jest.fn(async (url: string, init: RequestInit) => {
    const call = { url, init };
    calls.push(call);
    return handler(call);
  });
  globalThis.fetch = fetchMock as unknown as typeof fetch;

  let token: string | null = 'access-1';
  const unauthorised = jest.fn();
  const client = new ApiClient('http://api.test', {
    accessToken: overrides.accessToken ?? (() => token),
    refresh: overrides.refresh ?? (async () => {
      token = 'access-2';
      return true;
    }),
    onUnauthenticated: unauthorised,
  });
  return { client, calls, unauthorised, setToken: (value: string | null) => { token = value; } };
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  });
}

describe('ApiClient', () => {
  it('sends the bearer token and parses the payload', async () => {
    const { client, calls } = clientWith(() =>
      json({ resources: [{ id: 'r1', name: 'Room 1' }] }),
    );

    const result = await client.listResources();
    expect(result.resources).toHaveLength(1);
    expect(calls[0].url).toBe('http://api.test/v1/resources');
    expect((calls[0].init.headers as Record<string, string>).Authorization).toBe('Bearer access-1');
  });

  it('maps an error body onto ApiError with its code', async () => {
    const { client } = clientWith(() =>
      json({ error: { code: 'slot_taken', message: 'Another booking holds this slot.' } }, 409),
    );

    await expect(
      client.createHold({ resource_id: 'r1', starts_at: '2026-06-01T10:00:00Z', ends_at: '2026-06-01T11:00:00Z' }),
    ).rejects.toMatchObject({ code: 'slot_taken', status: 409 });
  });

  it('exposes slot_taken as a predicate rather than a string comparison at call sites', async () => {
    const { client } = clientWith(() =>
      json({ error: { code: 'slot_taken', message: 'taken' } }, 409),
    );
    const error = await client
      .createHold({ resource_id: 'r1', starts_at: 'a', ends_at: 'b' })
      .catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).isSlotTaken).toBe(true);
  });

  it('refreshes once on an expired token and replays the request', async () => {
    let attempt = 0;
    const { client, calls } = clientWith((call) => {
      attempt += 1;
      if (attempt === 1) {
        return json({ error: { code: 'session_expired', message: 'expired' } }, 401);
      }
      expect((call.init.headers as Record<string, string>).Authorization).toBe('Bearer access-2');
      return json({ id: 'b1', status: 'pending' });
    });

    const booking = await client.confirmBooking('b1');
    expect(booking.status).toBe('pending');
    expect(calls).toHaveLength(2);
  });

  it('reports the session as lost when the refresh fails', async () => {
    const { client, unauthorised } = clientWith(
      () => json({ error: { code: 'invalid_token', message: 'no' } }, 401),
      { refresh: async () => false },
    );

    await expect(client.listBookings()).rejects.toBeInstanceOf(ApiError);
    expect(unauthorised).toHaveBeenCalled();
  });
});
