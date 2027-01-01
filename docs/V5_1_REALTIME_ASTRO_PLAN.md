# CopyTyGo v5.1.0: Realtime + Astro development plan

**Status:** proposal, not an implemented feature or published release.
**Baseline:** CopyTyGo v5.0.1 (Go module `github.com/arfajhf/copytygo/v5`).
**Owner namespace:** `arfajhf/` branches, with review before merging.
**Terminology:** This proposal interprets "Astra" as the **Astro** frontend framework. Confirm before implementing the Astro preset.

## Scope and priorities

CopyTyGo v5.1.0 is a backwards-compatible minor release with three independent additions:

1. **Native WebSocket**, an optional Go transport integrated with CopyTyGo routes, middleware and application shutdown.
2. **Pusher Channels**, an optional hosted broadcasting backend with server-side private/presence authorization.
3. **Astro**, a new frontend preset alongside `typescript`, `react`, `vue` and `api`.

Keep the existing authentication installers, Go + TypeScript support, templates and projects working unchanged. Do not change `/v5` module import paths. Keep v5.0.1 on the stable release tag while features are tested in dedicated branches. A v6 breaking release is a separate 2027 milestone.

## Design: common event contract, separate transports

Introduce a small provider-neutral event API. These are **proposed** names, not available today:

```go
type Broadcaster interface {
    Broadcast(ctx context.Context, channel string, event string, payload any) error
}
```

- `realtime/native`: one-process WebSocket hub; handle client lifecycle, rooms, bounded per-client send queues, ping/pong, connection limits and graceful shutdown. Use a reviewed Go WebSocket library rather than hand-implementing protocol frames.
- `realtime/pusher`: adapter for the official `github.com/pusher/pusher-http-go/v5` server SDK, supporting publish, private/presence channel authorization and webhook validation where configured.
- `realtime`: shared validation and provider selection from explicit configuration. No connection or background goroutine when disabled.
- `frontend/src/realtime/`: typed browser client wrappers. Native transport can use the standard WebSocket API. Hosted transport uses `pusher-js`. A common subscription/publish concept should not promise identical features or protocol compatibility.
- The existing `events` package executes synchronous listeners within a process. Broadcasting may be triggered by event listeners, but must not silently replace `events.Emit` semantics or imply reliable async delivery.

### Example configuration (proposal)

```dotenv
# Realtime
REALTIME_DRIVER=disabled
REALTIME_ALLOWED_ORIGINS=
REALTIME_MAX_MESSAGE_BYTES=65536

# Pusher Channels (only when REALTIME_DRIVER=pusher)
PUSHER_APP_ID=
PUSHER_APP_KEY=
PUSHER_APP_SECRET=
PUSHER_APP_CLUSTER=
```

Keep `PUSHER_APP_SECRET` server-side. Only explicitly public configuration such as the app key and cluster may enter a browser bundle. Never log tokens, cookies, credentials, or full authorization request bodies.

### Native behavior

- Integrate a standard GET WebSocket upgrade route with existing `core.Handler` and route middleware; require an explicit route registration rather than enabling it for all apps.
- Authorize the handshake and each private channel subscription. Do not infer a user's right to a room from an untrusted client-supplied channel name.
- Validate `Origin` and same-site cookie/session behavior for browser connections. The upgrade request cannot rely on custom `Authorization` headers from the browser WebSocket constructor.
- Bound read size, queue size, clients per room and global connection count; close slow or abusive clients.
- Support intentional shutdown; no goroutine leaks. Avoid using an HTTP request context for the entire upgraded connection if it is canceled on handler return.
- Publish only to local clients in v5.1.0. Multi-instance native broadcasting requires a backplane such as Redis and belongs in a separately tested follow-up.

### Pusher behavior

- Integrate the official Go HTTP SDK for server-triggered events; browser clients connect to Pusher Channels, not to a Go native hub using Pusher protocol.
- Implement authenticated authorization endpoints for `private-` and `presence-` channel subscriptions using existing session/role checks. Apply CSRF protection as appropriate for cookie-based POST auth.
- Restrict event names, channel names and payload sizes; handle provider failures and rate limits with actionable errors.
- Never advertise automatic seamless migration or protocol-level parity between native WebSocket and Pusher.
- Pusher service availability, quotas and cost are external to CopyTyGo.

## Astro frontend preset

Current CopyTyGo `ctg new` supports `typescript`, `react`, `vue` and `api`. Add `astro` as an **opt-in** fifth preset to the interactive wizard and noninteractive flags.

Example (proposed):

```bash
ctg new myapp --frontend astro
cd myapp
ctg dev
ctg build
```

### Initial supported contract

- Generate `frontend/package.json`, `frontend/astro.config.mjs`, `frontend/tsconfig.json`, `frontend/src/pages/index.astro`, a typed API helper, and public assets. Use Astro and TypeScript; do not generate a second Go backend.
- `ctg dev` runs Go API and Astro dev tooling together with correct proxying of `/api` and optional `/ws`, without exposing dev ports to the public network.
- `ctg build` builds static Astro assets and Go; CopyTyGo serves the static output, preserving explicit Go API routes and asset routing. The build must work from the production directory and with nested assets and refreshes.
- The initial preset is **static output**. Astro does not need a Node server at runtime for static output. Dynamic content can load from Go APIs on the client.
- **Astro SSR is out of scope for the initial minor release**: on-demand rendering requires an appropriate runtime adapter (such as `@astrojs/node`) or a separate designed Go integration. Do not claim a Go binary alone executes Astro SSR.
- Existing `install:auth` templates must either be demonstrably compatible with Astro or fail with a clear supported-frontend message. No silently broken projects.
- Preserve working `react`, `vue`, `typescript` and `api` presets, including the Vite-based auth workflow.

## Work breakdown

### A. Native WebSocket implementation

- [ ] Agree on minimal event envelope and public API.
- [ ] Build Go hub, safe concurrency, bounded resource limits and lifecycle integration.
- [ ] Add private room authorization and cookie/origin security tests.
- [ ] Add browser TypeScript client and reconnect handling.
- [ ] Add a small live-notification example and documentation.
- [ ] Run race detector and load/disconnection tests.

### B. Pusher Channels adapter

- [ ] Add optional server SDK behind a provider interface.
- [ ] Provide safe env configuration and config validation.
- [ ] Implement private/presence authorization and identity mapping.
- [ ] Add a TS `pusher-js` client adapter with documented limits.
- [ ] Test with mocked HTTP endpoints; keep live provider credentials out of CI.

### C. Astro frontend preset

- [ ] Add `astro` to the project generator and interactive frontend selector.
- [ ] Generate a valid Astro TypeScript static site, API helper and assets.
- [ ] Implement correct `ctg dev` lifecycle/proxy and `ctg build` static serving.
- [ ] Test Linux and Windows build/install paths, asset URLs and deep links.
- [ ] Test auth compatibility explicitly and document limitations.
- [ ] Add Astro starter smoke test to CI without regressing existing presets.

### D. Release gates

- [ ] All Go tests, race tests, vet and builds green.
- [ ] Native and Pusher tests verify auth, invalid origins, unauthorized channels, flood control, disconnect and shutdown.
- [ ] Astro and all existing frontend starter smoke tests pass.
- [ ] End-to-end application test on PostgreSQL and MySQL still passes.
- [ ] Documentation, migration notes and real sample apps are complete.
- [ ] Release bump and tag only after owner approval; no direct changes to `main` during development.

## Open decisions

1. Confirm that "Astra" means **Astro** (`https://astro.build/`).
2. Choose the minimum common broadcasting API and whether native private/presence parity is needed in v5.1.0.
3. Confirm that static Astro is sufficient for initial release, with SSR as a later opt-in milestone.

## Reference material

- https://docs.astro.build/en/guides/on-demand-rendering/
- https://docs.astro.build/en/guides/integrations-guide/node/
- https://pusher.com/docs/channels/
- https://pusher.com/docs/channels/channels_libraries/libraries/
- https://github.com/pusher/pusher-http-go
- https://github.com/coder/websocket
