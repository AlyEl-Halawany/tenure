# 0005: React Native with Expo for the client

## Status

Accepted.

## Context

The API needs a client that people use standing in a corridor: open it, find a
resource, hold a slot, confirm before the hold lapses. That is one codebase
across iOS and Android, with push notifications for waitlist promotions, and a
UI that does not look like a stock component library. The API is described by
an OpenAPI document, and the client's types should come from it rather than
being written twice.

## Decision

React Native with the Expo SDK, TypeScript, React Navigation for the stack and
Redux Toolkit for session and booking state. `openapi-typescript` generates
`src/api/schema.ts` from `api/openapi.yaml` at build time, and one typed
`ApiClient` wraps fetch with the refresh-and-replay behaviour.

Expo because the toolchain is the part of React Native that costs days:
Metro configuration, native module linking, and build pipelines. Expo covers
everything this app needs (secure storage, notifications, status bar) without
ejecting.

## Consequences

- The client is a single TypeScript project; the API types cannot drift from
  the server without the generator noticing.
- The same screens build for the web through react-native-web, which is how
  the screenshots in this README are taken. That target is a convenience, not
  a supported product surface: `expo-notifications` has no web support, so
  nothing about push is exercised there.
- Store builds need either EAS or a local prebuild; this repository does not
  include one, and the app has not been run on a device from here.
- A native module that Expo does not wrap would require a development build.
  Nothing in the current feature set needs one.

## Alternatives considered

- **Bare React Native.** Full control over native code, and a week of setup
  before the first screen. Nothing here needs that control.
- **Flutter.** A good fit for dense custom UI, but a second language and no
  reuse of the generated TypeScript API types.
- **A web app only.** Simplest to ship, but no push notifications and no
  device storage for the refresh token, which is the wrong trade for a tool
  people check while walking to a room.
