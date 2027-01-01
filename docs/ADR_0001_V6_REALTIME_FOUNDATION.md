# CopyTyGo v6: architecture audit and realtime foundation (ADR 0001)

**Status:** implementation draft (January 2027).
**Basis inspected:** the published v5 source on `main`, not presumed v6 behavior.
**Decision owner:** CopyTyGo maintainers. This branch is not a stable release.

## Current v5 surface and evidence

| Area | Existing implementation | Relevant files | v6 integration decision |
| --- | --- | --- | --- |
| HTTP routing | `core.Application` implements `http.Handler`; routes use `core.Handler`, route/group/global middleware and a `*core.Context`. | `core/application.go`, `core/router.go`, `core/context.go` | Attach WebSocket upgrades through explicit `GET` routes; authorize before upgrading. |
| Lifecycle | `Application.Background` starts named background services; `Run` has signal handling and `http.Server.Shutdown`. | `core/application.go` | Realtime must register controlled close/shutdown hooks; HTTP shutdown alone does not close hijacked WebSocket connections. |
| Bearer token auth | `auth.Middleware`, `auth.Claims`, `RequireCurrentRole` support token claims and fresh DB role lookup. | `auth/auth.go` | Never rely on stale signed-role claims for private-channel authorization; verify current identity as required. |
| Browser auth | Session cookies and CSRF-protected requests through `BrowserAuth`. | `auth/browser.go`, `auth/web.go` | Cross-origin handshake and cookie validation require a specific reviewed origin/authorization policy. |
| Synchronous events | `events.Bus.On/Emit` invokes local synchronous listeners and returns listener errors. | `events/events.go` | Do **not** change the synchronous meaning of `Emit`. Broadcasting is separate and may be called from a listener. |
| Dependency injection | `foundation.RegisterDefaults` registers cache, events, storage, mail, queue, scheduler and health. | `foundation/provider.go` | Realtime service registration should be optional and must avoid provider initialization when disabled. |
| CLI project presets | `NewProjectWithOptions` validates `typescript`, `react`, `vue` and `api`; wizard offers the same four options. | `cli/project.go`, `cli/project_wizard.go` | Astro requires generator, wizard, assets, dev and production tests together. |
| Frontend runtime | Auth pages and dev Vite proxy in `frontend/server.go`; build pipeline in `cli/frontend.go`. | `frontend/server.go`, `cli/frontend.go` | Distinguish Astro static output from optional SSR with separate runtime. Dev WebSocket paths must not collide with Vite HMR. |
| Studio | Development-only local Studio and inspectors. | `studio/`, `core/application.go` | Any connection count inspector must redact channel details and remain dev-only. |
| Database | MySQL and PostgreSQL drivers with common query/migration layers. | `database/` | No DB dependency is required for initial in-process broadcaster; integration with auth may use existing DB. |

## Decisions and scope

1. **Distinct layers.** Preserve `events.Bus` for synchronous application events. Define `realtime.Broadcaster` for sending JSON channel events to a transport.
2. **Transport-neutral JSON envelope.** `realtime.Envelope` has `channel`, `event` and `data`. `data` is serialized JSON, not a double-quoted JSON string.
3. **Validation first.** Reject empty/oversized identifiers, whitespace, slashes and invalid JSON; default encoded-data limit is 64 KiB. Validate the payload *before* any subscriber receives it.
4. **Resource limits.** `realtime.Local` uses bounded per-subscriber channels (default 32 items), a max subscription count (default 1024) and nonblocking publish. Slow subscribers are disconnected; others may receive the same event, so the returned error can represent partial delivery.
5. **No authorization in the broker.** `Local.Subscribe` is low-level and must not be exposed directly to clients. Future WebSocket/Pusher handlers are responsible for authentication, channel policies and revocation. The transport is fail-closed for private channels.
6. **No implicit persistence.** The local broker is best-effort and in-process only. It does not survive restarts, guarantee delivery or broadcast between processes.
7. **No runtime impact by default.** Only applications that explicitly construct a `Local` instance allocate broker state. No background goroutines start from this package.
8. **Provider differences are explicit.** Native WebSocket is not wire-compatible with Pusher Channels. A future Pusher adapter should implement shared publish semantics only where appropriate.
9. **Framework versioning.** This draft is developed against the v5 codebase but is **not added to any v5 release**. The actual v6 module import path will be `github.com/arfajhf/copytygo/v6` after the separate module migration; no v5 tag is moved.

## New experimental Go API in this branch

```go
bus, err := realtime.NewLocal(realtime.Options{})
if err != nil {
    return err
}
defer bus.Close()

// Example only: this call must run after channel authorization.
updates, unsubscribe, err := bus.Subscribe("public:updates")
if err != nil {
    return err
}
defer unsubscribe()

if err := bus.Broadcast(ctx, "public:updates", "item.updated", map[string]any{"id": 1}); err != nil {
    return err
}
_ = updates
```

This is a **transport-independent local broadcaster**, not a WebSocket handler and not a drop-in event-stream replacement. The message channels are **not** authenticated by `Subscribe`. Never expose raw `Subscribe` on an untrusted network endpoint.

## Public API and compatibility boundaries

- The exact v6 public WebSocket API is **not frozen**. Propose `realtime.Handler` or a router helper only after handshake/origin/authorization design review and tests.
- Keep generated app entry points, `ctg new` semantics, auth installer and existing presets working during v6 work.
- Do not attach Go WebSocket connections to Vite's hot-reload WebSocket endpoint.
- If a server is scaled to multiple instances, a Redis or other backplane may be added later. Document ordering, presence and failure semantics rather than treating them as guaranteed.
- Avoid making Pusher credentials or browser session tokens available in generated public HTML.
- Preserve Go's major-version suffix rules in `UPGRADE_V6.md`. Do not move the existing v5.0.1 tag.

## Test matrix for this initial code

| Behavior | Check |
| --- | --- |
| JSON encoding and payload validation | `TestEnvelopeValidatesIdentifiersAndSize` |
| Multiple subscribers, unrelated channel isolation and independent JSON buffers | `TestLocalBroadcastIsolationAndUnsubscribe` |
| Slow subscriber eviction without blocking other readers | `TestLocalSlowConsumerIsDisconnected` |
| Subscription cap, canceled context, bounded payload and idempotent close | `TestLocalLimitsCancellationAndClose` |
| Concurrent publish, subscribe, unsubscribe and close (race detector) | `TestLocalConcurrentBroadcastSubscribeAndShutdown` |
| Existing apps | Full CI Go, generator, MySQL/PostgreSQL, Windows, frontend presets |

## Next tasks before native WebSocket is usable

- [ ] Select a maintained WebSocket library and record supported Go version and security behavior.
- [ ] Build explicit GET upgrade handler that uses existing middleware and validates Origin against a configured allowlist.
- [ ] Map session/bearer identity to subscriptions and enforce channel policies; define current-role revalidation during long-lived connections.
- [ ] Integrate the broker with connection lifecycle, ping/pong, graceful shutdown and client backpressure.
- [ ] Add TypeScript client and end-to-end handshake/event/reconnect tests.
- [ ] Add Pusher adapter in a separate change, with mocked provider and private/presence authorization tests.
- [ ] Add Astro generator and static deployment contract in a separate change.
- [ ] Review the v6 major module migration and preserve v5 releases.

## Release safety

Do not merge this prototype into the released v5 branch without an explicit compatibility decision. The intended sequence is architecture review, dedicated feature branches, v6 module migration, integration and migration tests, and maintainer-approved major release.
