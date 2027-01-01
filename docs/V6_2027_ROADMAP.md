# CopyTyGo v6.0.0: 2027 Architecture and Development Roadmap

Status: planning and design. No v6 features, tags, or releases exist yet.
Target: a major release during 2027 after all release gates are complete.
Current stable baseline at planning time: v5.0.1.
Branch namespace: `arfajhf/`. Protect `main` from unfinished v6 implementation.

## Vision

Build a complete, secure Go + TypeScript full-stack developer experience around three principles:
1. Easy to Learn: short conventions, high-quality error messages, clear examples.
2. Easy to Build: compatible frontend choices, predictable CLI, consistent realtime API.
3. Ready to Scale: observable operations, resource limits and explicit deployment pathways.

Do not publish v6 solely to meet a calendar deadline. A new major version is justified by the reviewed architecture/API changes and migration plan, not simply by adding optional features.

## Confirmed core scope for v6

### 1. Native WebSocket support

- Optional Go-native WebSocket server integrated into the current routing and middleware stack.
- Typed TypeScript client, explicit connection lifecycle, reconnect support and event subscriptions.
- Room/channel routing, user-based authorization, origin validation and secure session integration.
- Ping/pong, bounded write queues, message size limits, connection limits and graceful shutdown.
- In-process broadcast initially; test/discuss Redis backplane for horizontal multi-instance deployment.
- No extra service or background process unless realtime is configured.
- Do not assume native transport implements the Pusher Channels wire protocol.

### 2. Pusher Channels integration

- Optional hosted broadcast provider, using official server and browser SDKs.
- Event publishing and channel subscription support, with secure private and presence auth endpoints.
- The server controls permissions and signing; do not leak app secrets to frontend bundles.
- Shared high-level broadcast API where semantics align, provider-specific behaviors documented.
- Provider failures, quotas and configuration errors surfaced safely.

### 3. Astro frontend preset

- Add `astro` to the `ctg new` frontend choices beside TypeScript, React, Vue and API-only.
- Generate TypeScript-ready Astro pages, typed Go API helper, public assets and build scripts.
- Integrate frontend and Go development with correct API and WebSocket paths.
- Build Astro static output and serve it from the Go application in production.
- Offer dynamic UI through browser requests to the Go API.
- Astro server-side rendering is not automatically served by a Go binary; SSR requires an adapter and a runtime. Treat SSR integration as a separately scoped optional feature.
- Either fully support the existing auth installer for Astro or explicitly reject unsupported combinations with actionable CLI errors.

## Additional recommended v6 work

### Priority A: cohesive platform capabilities

4. Unified authorization and channel policy:
   - Centralize permissions for HTTP routes, WebSocket subscriptions and Pusher auth.
   - Reuse existing login/session/role systems rather than creating a second authentication implementation.
   - Reject all unauthenticated private subscriptions by default.
5. v6 migration and compatibility tooling:
   - Change Go module identity to `github.com/arfajhf/copytygo/v6` only in v6 development.
   - Provide clear `UPGRADE_V6.md` with import changes, breaking API changes and tested v5 starter upgrades.
   - A safe diagnostic `ctg upgrade:check` is a proposal, not an existing command. Require user review and backup; never blindly overwrite app files.
6. OpenAPI and typed API contract:
   - Explore opt-in generated OpenAPI specifications from explicitly described routes, requests and responses.
   - Explore generation of a typed TypeScript API client that works across TS, React, Vue and Astro.
   - Avoid claiming precise OpenAPI schemas can be inferred from arbitrary Go handlers.

### Priority B: operational reliability, only after the core three work

7. Optional Redis realtime backplane for cross-process fan-out:
   - Design presence/room coordination separately, not as automatic parity with the hosted Pusher service.
   - Account for delivery guarantees, reconnection, ordering and duplicate events.
8. CopyTyGo Studio realtime diagnostics:
   - Add dev-only connection counts, channel membership and event tracing, with payload redaction.
   - Keep Studio unavailable in production by default.
9. Official examples and documentation:
   - Real chat/notification demo; authenticated private channel demo; Astro + Go API sample.
   - Versioned documentation and snippets on copytygo.org.

### Deferred beyond v6 initial scope unless explicitly approved

- Native protocol compatibility with Pusher Channels.
- Automatic seamless failover across native WebSocket and hosted Pusher.
- Running Astro SSR inside a Go binary without an adapter/runtime.
- Implicit database/event transaction guarantees or reliable delivery without an explicit queue/outbox.
- Broad rewrites of current working modules with no identified breaking issue.

## Architecture sketch

```text
Frontend presets
  TypeScript | React | Vue | Astro | API-only
            |        |
   Typed API client   Realtime browser adapter
            |        |
        Go HTTP routes + existing auth/policies
                         |
                Application event contracts
                         |
                Broadcaster interface
                 /                 \
     Native WebSocket hub      Pusher Channels
         (optional)              (optional)
           |
       Redis backplane (optional, later gate)
```

Example contract is a proposal, not current API:

```go
type Broadcaster interface {
    Broadcast(ctx context.Context, channel, event string, payload any) error
}
```

Proposed configuration must default to disabled and have safe validation:

```dotenv
REALTIME_DRIVER=disabled
REALTIME_ALLOWED_ORIGINS=
REALTIME_MAX_MESSAGE_BYTES=65536

PUSHER_APP_ID=
PUSHER_APP_KEY=
PUSHER_APP_SECRET=
PUSHER_APP_CLUSTER=
```

Avoid printing secrets, session cookies or sensitive realtime messages.

## Delivery sequence

**Phase 0: Architecture and v5 audit**
- [ ] Audit v5 HTTP router, auth, events, frontend generation, CI and existing production contracts.
- [ ] Freeze public v6 API design and record intentional backwards-incompatible differences.
- [ ] Decide which Astro combinations and realtime provider features are supported.

**Phase 1: Realtime core**
- [ ] Implement optional, tested native WebSocket with safe resource limits.
- [ ] Implement shared event contract, channels, policies and typed TS client.
- [ ] Complete load tests, auth security tests and race detector checks.

**Phase 2: Pusher provider**
- [ ] Implement opt-in Pusher Channels integration and authorization endpoints.
- [ ] Add mocked provider tests, error handling and sample projects.

**Phase 3: Astro preset and unified developer workflow**
- [ ] Extend generator, dev tooling, build, production static serving and assets.
- [ ] Verify existing frontend presets and auth compatibility.
- [ ] Complete Linux and Windows CI smoke tests.

**Phase 4: Additional high-value improvements**
- [ ] Decide OpenAPI/typed-client generator implementation.
- [ ] Decide Redis scale-out requirements based on measured single-instance behavior.
- [ ] Improve Studio realtime diagnostics without exposing private data.

**Phase 5: Major release**
- [ ] Establish `github.com/arfajhf/copytygo/v6` module path and update all generated import paths.
- [ ] Write and verify v5-to-v6 migration steps, including v5.0.1 projects with auth.
- [ ] Run end-to-end MySQL/PostgreSQL, Go race tests, Windows/Linux, all frontend presets, stress tests and security reviews.
- [ ] Publish complete versioned docs, release notes and at least one real project demo.
- [ ] Obtain maintainer approval before merge, tag and release. Never alter the existing immutable v5 tags.

## Acceptance criteria

- New features default to disabled unless the user opts in.
- Existing default v5 starter can be migrated with documented steps and no lost data.
- HTTP, event and realtime policies cannot be bypassed by changing transport.
- Provider choices have explicit compatibility and limitations.
- `ctg dev` / `ctg build` work with all declared supported frontend presets.
- All CI checks pass on release candidate and on the resulting `main` commit.
- The major release must create a new immutable v6 tag and never repurpose a v5 tag.

## Review decisions

1. Confirm v6 target: **yes**, includes Native WebSocket, Pusher Channels and Astro.
2. Confirm Astro starts as static output; SSR requires separately scoped integration.
3. Decide whether unified API contracts and safe upgrade tooling are launch requirements or stretch goals.
4. Decide whether Redis scale-out and Studio realtime diagnostics are required for v6.0.0 or later minor v6 versions.

## Technical references

- https://go.dev/ref/mod
- https://docs.astro.build/en/guides/on-demand-rendering/
- https://pusher.com/docs/channels/
- https://github.com/coder/websocket
