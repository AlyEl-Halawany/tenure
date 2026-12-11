# Tenure client

React Native app for the booking service: Expo, TypeScript, React Navigation,
Redux Toolkit, and a typed API client derived from `api/openapi.yaml`.

## Running

```
npm install
export EXPO_PUBLIC_API_URL='http://192.168.1.20:8080'   # your machine, not the phone
npm start
```

On a physical device `localhost` is the device itself, so the API URL has to be
the address of the machine running `tenured` on the same network.

```
npm run typecheck   # tsc --noEmit
npm test            # jest
npm run api:types   # regenerate src/api/schema.ts from the OpenAPI document
```

## Structure

```
src/api/        typed client, generated schema, secure session storage
src/store/      Redux Toolkit slices: auth, resources, bookings, waitlist
src/screens/    sign in, resources, one resource, booking detail, bookings, waitlist
src/components/ hairlines, labels, pills, rows, buttons
src/lib/        time formatting and countdowns
src/notifications/ push registration
```

`src/api/schema.ts` is generated from `api/openapi.yaml`. Every request and
response type in the app is an alias into it (`src/api/types.ts`), so a change
to the API contract breaks the typecheck rather than shipping silently. CI
regenerates the schema and fails on any diff, so a server change that is not
reflected here cannot merge.

## Design

The screens are built as a dense dark surface rather than a card layout:
hairline dividers, upper-case micro-labels, monospaced values, one accent colour
reserved for live states and the primary action. No shadows, no rounded cards,
no navigation chrome inside the content area.

## Push notifications

The app registers an Expo push token and posts it to `/v1/devices`. The server
sends through Expo's push service when `TENURE_PUSH_PROVIDER=expo`. Without a
token, or on a simulator, the in-app inbox still carries every notification:
`/v1/notifications` is the same table the outbox drains from.

Push delivery needs `expo-notifications` credentials for a real build; in
development the app shows the inbox instead. Nothing in the app depends on a
notification arriving.
