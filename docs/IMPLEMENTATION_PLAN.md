# Implementation Plan — Sambee-inspired features for our Filestash fork

**Deployment context:** self-hosted, internal network, **SMB passthrough** (IdP `passthrough` → `attribute_mapping` → samba backend). Priorities, in order: **security & auditability → SMB performance/correctness → editing UX → ops → sharing & desktop integration.**

Feature ideas are distilled from [`sambee-app/sambee`](https://github.com/sambee-app/sambee) (an SMB-first browser file manager) and mapped onto Filestash's existing extension points.

## Guiding principles

1. **Build as plugins, not core forks.** Use the `Hooks.Register.*` surface (`server/pkg/kernel/plugin.go`) and `server/pkg/core` interfaces. Register in `server/plugin/index.go`. This keeps us rebaseable on upstream.
2. **Tests ship with each feature.** Upstream has **0 Go unit tests**; we add table tests + a `fakeBackend` as we go. Nothing merges to our `master` without `go test ./...` green.
3. **Privacy first.** Telemetry stays compiled out (Phase 0); no new outbound calls without an explicit, documented config flag that defaults off.
4. **Each feature is independently shippable** behind config, so we can deploy incrementally.

## Effort key
`S` ≈ ≤2 days · `M` ≈ 3–8 days · `L` ≈ 2–4 weeks (one dev). IDs (`SEC-1`…) are stable and referenced by `docs/TRACKER.md`.

---

## Phase 0 — Foundations (enablers)

| ID | Item | Hook / area | Effort | Notes |
|----|------|-------------|--------|-------|
| F-1 | GitHub Actions CI | repo | S | build matrix (amd64/arm64), `go vet`, `go test ./...`; mirror Jenkinsfile's `plg_image_c`→`plg_image_golang` swap for CGO-free builds |
| F-2 | Unit-test seed + `fakeBackend` | `pkg/utils`, `pkg/core` | S | crypto round-trip, path utils, Form JSON, `GenerateID`; an in-memory `IBackend` for handler tests |
| F-3 | Hard-disable telemetry | `pkg/middleware/telemetry.go` | S | neutralize `Flush()`/`Record`; assert `log.telemetry=false`; already scoped as a 5-line patch |
| F-4 | Plugin-authoring dev doc | `docs/` | S | document the `init()`+`Hooks.Register` lifecycle, `Init/LoginForm`, `Form`/`FormElement` |

**Exit criteria:** green CI on every push; a template plugin + test others can copy.

---

## Phase 1 — Security & auditability (highest value)

### SEC-1 — Audit log plugin + admin viewer · `AuditEngine(IAuditPlugin)` · **M**
- **What:** record change events (create/rename/delete/content-modify; not reads), with dedup of rapid re-saves (≤1 event / 24 h per user+file), retention + max-entries caps.
- **Why:** Filestash's `IAuditPlugin` interface exists but is unimplemented; essential for an internal multi-user NAS.
- **Approach:** implement `IAuditPlugin`; storage = sqlite (reuse the pattern in `plg_metadata_sqlite`) or append-only JSONL; admin viewer via an `HttpEndpoint` + a back-office page; filters (user, path, action, time).
- **Data:** `audit(id, ts, user_hash, action, connection, path, from_path, size, request_id)`.
- **Risks:** path privacy (store under the same secret scheme; allow path hashing); volume (enforce retention).

### SEC-2 — Generic OIDC / OAuth2 auth · `plg_authenticate_openid` · **M** · ✅
- **Done:** standards OIDC authorization-code flow with **PKCE (S256)** and ID-token verification. `Setup/EntryPoint/Callback`; OIDC discovery (`/.well-known/openid-configuration`) + JWKS fetch, both TTL-cached; ID token validated for signature (RS256/384/512 via JWKS), `iss`, `aud`, `exp`, and `nonce`. Claims (`sub`/`email`/`name`/`preferred_username`/`groups`/`roles`/…) are exposed to `attribute_mapping` exactly like `passthrough`, so it composes with the samba backend.
- **State trick:** `Callback()` has no `*http.Request`, so the PKCE verifier/nonce/redirect_uri travel in an AES-GCM-encrypted `state` blob (the IdP only sees ciphertext), with an optional `redirect_url` override for reverse-proxy setups.
- **Safety:** fully additive — inert unless an admin sets `identity_provider.type=openid`. No new direct deps (`golang-jwt/jwt/v5` + stdlib).
- **Verified:** unit-tested — token validation (valid/expired/wrong iss/aud/nonce/signature), PKCE RFC 7636 vector, state round-trip, JWK→RSA, claim mapping. **Needs a live IdP (Keycloak/Entra/Okta) to validate the end-to-end flow.**
- **Still open:** refresh-token handling; EC/ES256 keys (RSA only today).

### SEC-3 — Auth rate-limiting / lockout · `plg_security_ratelimit` · **S–M** · ✅
- **Finding:** Filestash already has a *global* request rate limiter and `plg_security_authlock` (a global login kill-switch) — but nothing does **per-IP failed-login lockout**, the actual brute-force defense.
- **Done:** a new `plg_security_ratelimit` middleware. On POST to the user/admin session endpoints it keys by client IP (left-most `X-Forwarded-For`, else peer): a 2xx clears the counter; a 4xx increments it over a sliding window, and after `auth_lockout_max` failures the IP is locked out for `auth_lockout_minutes` (429). Successful logins never count, so ordinary users are unaffected.
- **Config:** `features.protection.auth_lockout` (default **on**), `auth_lockout_max` (10), `auth_lockout_minutes` (15).
- **Verified:** limiter logic (lockout/reset/window/isolation) and helpers (auth-path match, client IP, status) unit-tested; links into the `fts5` binary.

### SEC-4 — Per-directory authorisation policy · `plg_authorisation_rules` · **M** · ✅
- **Done:** an `IAuthorisation` plugin with a first-match-wins rule engine — rules of `{users, paths (prefix), actions (read/write/*), effect}` evaluated against the session user, the mapped action, and the path. `Ls` gates listability; the write methods gate capability flags, so a read-only rule yields a read-only view.
- **Safety:** guaranteed no-op unless `authorisation.enable` (default false); configurable default decision (`authorisation.default`, default allow); and it **fails open** — invalid rules JSON disables enforcement and logs, so it can never lock users out. Rules reload on config change.
- **Still open:** group-based matching (only per-user today) and a DB-backed rule store; a nicer admin editor than the JSON field.

**Exit criteria:** every auth path logged; OIDC usable alongside SMB passthrough; lockout + per-dir policy enforced and tested.

---

## Phase 2 — SMB performance & correctness

### SMB-1 — Pooled-session reuse + stale reconnect · `plg_backend_samba` · **M** · ✅ (re-scoped)
- **Finding:** the backend **already pools** `smb2.Session`/`Share` via `SambaCache`, keyed by the full params (incl. credentials, so no cross-identity reuse), with a 5-min idle TTL and an `inflight`-guarded eviction. "Add pooling" was therefore the wrong framing.
- **Done:** the real gap was reusing a **dead** cached session (idle server timeout, blip, restart) with no check. Added an idle-gated liveness probe — sessions used within `sambaIdleProbeSeconds` (30s) are handed back untouched (hot path unchanged); idle ones are probed (cheap `Stat(".")`), and a dead session is evicted and re-dialed. Gated by a `samba.healthcheck` config flag (default on) as a kill-switch.
- **Still open:** the live probe/reconnect must be validated against a real NAS (not integration-testable in CI). Follow-ups: make the idle TTL configurable; classify broken-pipe errors mid-operation for in-flight reconnect.

### SMB-2 — Directory listing cache · `plg_backend_samba` · **M** · ✅
- **Done:** a short-TTL (`samba.ls_cache_seconds`, default 10s, 0 disables) cache of `Ls` results, stored on the pooled `*Samba` so it is scoped to one connection/identity and dies with the session. Mutations through the session (Mkdir/Rm/Mv/Save/Touch) invalidate the affected directory key(s), so the only staleness window is cross-session writes within the TTL. Memory is bounded (expired-purge at a cap; short TTL). `"/"` (share list) is not cached.
- **Still open:** cross-session invalidation is time-based only until SMB-4 (live monitoring) lands; an optional background index for search is deferred.
- **Risks:** bound memory (handled); cross-session staleness ≤ TTL.

### SMB-3 — File lock manager · `plg_handler_locks` · **M** · ✅ (backend; UI deferred)
- **Done (backend):** `plg_handler_locks` — an in-process advisory lock registry (TTL, acquire/refresh/release, conflict detection, bounded) exposed as session-aware endpoints `POST/PUT/DELETE/GET /api/lock` and `GET /api/locks`. Locks are keyed by a **user-independent** resource (server+share+path), owner = `GenerateID`; the token secret guards refresh/release.
- **Advisory by design:** adds endpoints only; it does **not** enforce at the storage layer, so it cannot block legitimate I/O (zero regression risk).
- **Still open (UI):** wire the editor to acquire on open, heartbeat via `PUT`, release on close, and warn on conflict — a frontend task (RxJS SPA). Optional later: opt-in `Save` enforcement behind a default-off flag.

### SMB-4 — Live directory monitoring → push · **L** · ✅ (already present, re-scoped)
- **Finding:** Filestash already does this, via **SSE + an operation journal** rather than WebSocket. Every file op calls `journal.PublishFS`; `GET /api/files/watch` (`handler_watch.go`) streams mutation events for the session's storage to subscribers; and the frontend (`model_files.js`) opens an `EventSource` and live-refreshes the current directory when another client changes it. So multi-user live updates work end to end today.
- **Remaining gap (optional follow-up):** this reflects changes made **through Filestash**, not ones made **directly on the SMB share** (another SMB client, the NAS itself) — those would need SMB change-notify fed into the journal. SMB change-notify support varies and is hard to validate without external writers; deferred as a deeper, SMB-specific add. SMB-2's cache is invalidated per-session on writes, which covers the common case.

**Exit criteria:** measurable latency drop on repeat navigation; no cross-identity session reuse; safe concurrent editing.

---

## Phase 3 — Viewers & editing UX (frontend)

> Note: Filestash's frontend is a custom RxJS/TS SPA (not React). These land as frontend overrides via `Static`/`StaticPatch`/`CSS` plus any needed `HttpEndpoint` for server-side rendering/derivatives.

| ID | Feature | Effort | Notes |
|----|---------|--------|-------|
| UX-1 | Robust PDF viewer + rendered-derivative cache | M | normalize/repair problematic PDFs server-side; cache renders (cf. `pdf_normalizer`/`pdf_derivative_cache`) |
| UX-2 | Markdown WYSIWYG w/ table editing | M | richer than the CodeMirror editor |
| UX-3 | Draft recovery / autosave | S–M | recover unsaved edits after disconnect — valuable over flaky SMB |
| UX-4 | In-browser archive (zip) browse / extract / create | M | resumable archive operations |
| UX-5 | Image viewer breadth (multi-page TIFF/ICO, DCM) + ImageMagick preprocessor | M | reuse `Thumbnailer`/`ProcessFileContentBeforeSend` |
| UX-6 | Delete action in every viewer (confirm + `Del`) | S | small cross-cutting UX gap |

---

## Phase 4 — Collaboration & ops

| ID | Feature | Hook | Effort | Notes |
|----|---------|------|--------|-------|
| OPS-1 | Health dashboard (disk, mem, runtime) | `plg_handler_health` | M ✅ | admin-only `/healthz/system` JSON; SMB-reachability probe + admin UI dialog deferred |
| OPS-2 | Cross-connection copy/move | core/handlers | M | move between two shares/backends in one op |
| OPS-3 | Recent files / recent directories | `Metadata` + widget | S | extend `plg_widget_recent` |
| OPS-4 | Mobile-first UI polish + theming | `Static`/`CSS` | M | compact actions, drawer nav |
| OPS-5 | Prometheus `/metrics` | `HttpEndpoint` | S | good first standalone plugin; per-backend latency |

---

## Phase 5 — Secure sharing & desktop integration (largest, optional)

### SHARE-1 — E2E-encrypted public share links via isolated container · **L**
- **What:** internal backend never internet-exposed; a hardened public container stores only end-to-end-encrypted blobs (keys never land there); link embeds the key; options: password (combined with key), expiry/auto-delete, max-download count; **upload links** tied to a dir with a size cap.
- **Why:** a far safer external-sharing model than built-in shares for an internal NAS.
- **Risks:** key management, container hardening, pull/sync scheduling — design doc required before build.

### DESK-1 — Desktop "Companion" helper · **L**
- **What:** open a file in its native desktop app (Word/Excel/Photoshop) from the browser, edit, auto-upload changes back; local-drive access; PIN-based pairing.
- **Why:** upstream only has an `xdg-open` hook; a real companion closes the "edit in native app" gap.
- **Risks:** cross-platform packaging (Tauri-style), auth/pairing security, conflict handling with SMB-3 locks.

---

## Sequencing & dependencies
- **Phase 0 before everything** (CI + tests gate all merges).
- **SEC-1 (audit)** underpins SEC-3 and OPS-1 (shared event sink) — do it first in Phase 1.
- **SMB-2 (cache)** depends on **SMB-4 (monitoring)** for correct invalidation; ship SMB-2 with TTL first, wire SMB-4 later.
- **SMB-3 (locks)** should precede **DESK-1** (native-app editing needs locking).
- Phase 5 items each need a **design doc + threat model** before implementation.

## Recommended first slice (≈2–3 weeks)
`F-1 → F-2 → F-3` (foundations), then `OPS-5` (metrics, a throwaway "hello-world" plugin), then `SEC-1` (audit). That yields green CI, a proven plugin loop, and the single highest-value security feature.
