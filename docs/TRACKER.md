# Implementation Tracker

Living status for the work in `IMPLEMENTATION_PLAN.md`. Update the **Status** column in PRs. Legend: ⬜ todo · 🟡 in progress · ✅ done · ⏸️ blocked · ❌ dropped.

**Status key:** Effort `S`≤2d · `M`3–8d · `L`2–4w. Keep IDs stable.

## Phase 0 — Foundations
| ID | Item | Hook / area | Effort | Status | Owner | PR | Notes |
|----|------|-------------|:------:|:------:|-------|----|-------|
| F-1 | GitHub Actions CI (build/vet/test) | repo | S | ✅ | claude | `impl/phase0-foundations` | `.github/workflows/ci.yml`; amd64, CGO-free + fts5 |
| F-2 | Unit-test seed + `fakeBackend` | utils/core | S | ✅ | claude | `impl/phase0-foundations` | crypto, path, GenerateID tests + in-memory `coretest.FakeBackend` |
| F-3 | Hard-disable telemetry | middleware | S | ✅ | claude | `impl/phase0-foundations` | `telemetryDisabled` const guards `Record`/`Flush` |
| F-4 | Plugin-authoring dev doc | docs | S | ✅ | claude | `pr/f4-plugindoc` | `docs/PLUGIN_AUTHORING.md` — hands-on guide grounded in the shipped plugins; verified against source |

## Phase 1 — Security & auditability
| ID | Item | Hook | Effort | Status | Owner | PR | Notes |
|----|------|------|:------:|:------:|-------|----|-------|
| SEC-1 | Audit log + admin viewer | `AuditEngine` | M | ✅ | claude | `impl/sec1-audit-log` | `plg_audit_log`: sqlite store, capture middleware, 24h save dedup, retention, admin viewer |
| SEC-2 | Generic OIDC/OAuth2 auth | `plg_authenticate_openid` | M | ✅ | claude | `pr/sec2` | auth-code + PKCE, JWKS ID-token verify, claims→attribute_mapping; off by default; needs live-IdP validation |
| SEC-3 | Auth rate-limit / lockout | `plg_security_ratelimit` | S–M | ✅ | claude | `pr/sec3` | per-IP failed-login lockout on session endpoints; config `features.protection.auth_lockout*`, default on |
| SEC-4 | Per-directory authz policy | `plg_authorisation_rules` | M | ✅ | claude | `pr/sec4` | first-match rule engine (users/paths/actions/effect); off by default (`authorisation.enable`), fails open; group matching TODO |

## Phase 2 — SMB performance & correctness
| ID | Item | Hook | Effort | Status | Owner | PR | Notes |
|----|------|------|:------:|:------:|-------|----|-------|
| SMB-1 | Pooled-session reuse + stale reconnect | `plg_backend_samba` | M | ✅ | claude | `pr/smb1` | re-scope: pooling already existed; added idle-gated liveness probe + reconnect, config kill-switch. NEEDS NAS validation |
| SMB-2 | Dir listing cache | `plg_backend_samba` | M | ✅ | claude | `pr/smb2` | per-session TTL'd `Ls` cache (`samba.ls_cache_seconds`, default 10s), write-invalidated; search index deferred |
| SMB-3 | Advisory lock service | `plg_handler_locks` | M | ✅ | claude | `pr/smb3` | backend: `/api/lock(s)` acquire/refresh/release, user-independent resource keys; editor UI wiring deferred |
| SMB-4 | Live dir monitor → push | SSE + journal | L | ✅ | (upstream) | — | already present: `/api/files/watch` SSE + journal + frontend EventSource; direct-on-NAS change-notify = optional follow-up |

## Phase 3 — Viewers & editing UX
| ID | Item | Effort | Status | Owner | PR | Notes |
|----|------|:------:|:------:|-------|----|-------|
| UX-1 | Robust PDF viewer + derivative cache | M | ⬜ | | | |
| UX-2 | Markdown WYSIWYG + tables | M | ⬜ | | | |
| UX-3 | Draft recovery / autosave | S–M | ⬜ | | | |
| UX-4 | Archive (zip) browse/extract/create | M | ⬜ | | | |
| UX-5 | Image viewer breadth + ImageMagick | M | ⬜ | | | TIFF/ICO/DCM |
| UX-6 | Delete action in viewers | S | ⬜ | | | confirm + `Del` |

## Phase 4 — Collaboration & ops
| ID | Item | Hook | Effort | Status | Owner | PR | Notes |
|----|------|------|:------:|:------:|-------|----|-------|
| OPS-1 | Health dashboard | `plg_handler_health` | M | ✅ | claude | `pr/ops1-health` | admin-only `/healthz/system` JSON (uptime/go/memory/disk); admin UI dialog is a frontend follow-up |
| OPS-2 | Cross-connection copy/move | core | M | ✅ | claude | `pr/ops2-copy` | new `POST /api/files/cp` recursive copy; backend-agnostic engine serves same- and cross-connection (via encrypted `to_session`); frontend connection-picker UI deferred |
| OPS-3 | Recent files/dirs | `Metadata`+widget | S | ✅ | claude | `pr/ops3-recent` | enabled `plg_widget_recent` (was unbuilt); config-gated off by default; AI sub-feature must stay off / internal-LLM only |
| OPS-4 | Mobile UI + theming | `Static`/`CSS` | M | ✅ | claude | `pr/ops4-theme` | re-scope: responsive (57 `@media` rules) + dark mode already existed; added persisted Auto/Light/Dark override + `window.setTheme` API + front-office toggle. Admin + deep mobile polish out of scope |
| OPS-5 | Prometheus `/metrics` | `HttpEndpoint` | S | ✅ | claude | `impl/ops5-metrics` | `plg_handler_metrics`, dependency-free text exposition + request middleware |

## Phase 5 — Secure sharing & desktop (optional, largest)
| ID | Item | Effort | Status | Owner | PR | Notes |
|----|------|:------:|:------:|-------|----|-------|
| SHARE-1 | E2E-encrypted public share/upload links | L | ⬜ | | | needs design doc + threat model |
| DESK-1 | Desktop Companion (native open + upload-back) | L | ⬜ | | | needs design doc; depends on SMB-3 |

---

## Suggested first slice (≈2–3 weeks)
`F-1` → `F-2` → `F-3` → `OPS-5` (hello-world plugin) → `SEC-1` (highest-value security feature).

## Changelog
- 2026-12-02 — F-4 on `pr/f4-plugindoc`: `docs/PLUGIN_AUTHORING.md` — a hands-on, copy-pasteable plugin-authoring guide (mental model, package anatomy, the `Hooks.Register.*` surface, a full admin-endpoint walkthrough, middleware gates, config/admin-form schema, the core interfaces, CGO-free sqlite, build + sandbox/CI notes, and this fork's conventions: default-off, no external callouts, never `os.Exit`, test with `FakeBackend`). Every API claim (`Backend.Register`, the middleware names, `WithBase`, `FormElement` fields) was verified against the source. Directly supports the goal of writing new in-house plugins. **Phase 0 now complete (F-1..F-4).**
- 2026-12-02 — OPS-4 on `pr/ops4-theme`: re-scoped after audit — the fork already ships responsive layouts (57 `@media` rules across filespage/adminpage/viewerpage) and a working dark mode (`designsystem_darkmode.css`) that auto-follows `prefers-color-scheme` and reacts live. The genuine gap was that the theme was *locked* to the OS with no persisted user choice. Reworked `setup_device()` in `ctrl_boot_frontoffice.js` into a 3-state preference (Auto/Light/Dark) persisted in `localStorage` (try/catch, private-mode safe); "Auto" keeps following the OS live, the other two override it. Exposed `window.getTheme`/`window.setTheme` (+ a `themechange` event) for any future settings UI, and injected a small, unobtrusive front-office toggle (fixed bottom-left, print-hidden, skipped inside iframes/embeds). Fully self-contained vanilla JS/CSS — no component-tree, CSS-manifest or build changes; backward-compatible (Auto users behave exactly as before). Boot module passes `node --check`. Admin theming and device-specific mobile polish left as follow-ups. **Phase 4 (Collaboration & ops) complete: OPS-1/2/3/4/5 all done.**
- 2026-12-02 — OPS-2 on `pr/ops2-copy`: `POST /api/files/cp` — the first real **copy** operation (Filestash shipped only `mv`). A backend-agnostic recursive engine (`copyTree`) streams `Cat`→`Save` and recreates directories via `Ls`+`Mkdir`, depth-bounded (64) against cyclic trees, never mutating the source. It serves two cases from one path: same-connection copy (default), and **cross-connection** copy when the caller passes `to_session` — an encrypted connection token (decrypted with the server key, so a path alone can't reach another backend) whose backend + chroot resolve the destination. Read-authz runs against the source context, write-authz against the destination context; copying a folder into itself is rejected. Engine unit-tested (single file, nested dir, cross-backend isolation, depth guard) with two `FakeBackend`s; links into the full `fts5` binary. Frontend connection-picker UI to drive cross-connection copy is deferred (consistent with the other deferred frontend wiring). **Phase 4 ops: OPS-1/2/3/5 done; only OPS-4 (mobile/theming) remains.**
- 2026-12-02 — OPS-3 on `pr/ops3-recent`: enabled `plg_widget_recent` — the fork already carried a full "Recent" virtual-folder widget (tracks ls/cat/save/rm/mkdir into a per-user sqlite `recent.db`, with search) but it was never blank-imported into `server/plugin/index.go`, so it never compiled in. Added the one import line; no behaviour change beyond that. **Privacy posture:** the whole feature is off by default (`features.recent.enable=false`); its optional AI search (`features.recent.enable_ai`, also default false) calls an external LLM (`features.recent.model_address`, default `https://api.openai.com/v1/chat/completions`) — for this internal/telemetry-disabled deployment leave AI off, or point `model_address` at an on-prem LLM before enabling. Plugin build/vet green; links into the full `fts5` binary. **Phase 4 ops now: OPS-1, OPS-3, OPS-5 done; OPS-2 (cross-connection copy/move) and OPS-4 (mobile/theming) remain.**
- 2026-12-02 — OPS-1 on `pr/ops1-health`: `plg_handler_health` — admin-only `GET /healthz/system` returning uptime, Go runtime, memory and disk usage of the state volume (build-tagged `syscall.Statfs`; no-op off Linux). Complements `/healthz` (liveness) and `/metrics` (Prometheus). Snapshot + disk helper unit-tested; links into the `fts5` binary. Admin-console dialog + per-SMB-connection reachability probe deferred (frontend / config-dependent).
- 2026-12-02 — **RESOLVED (root cause found):** samba + passthrough login. Decrypted the user's `config.json` params with their `secret_key` using the app's own crypto (`DecryptString(Hash(Hash("PROOF_"+secret,16),16), …)`): `identity_provider.params` = `{"strategy":"username_and_password"}` (correct) but **`attribute_mapping.params` = `{}`** (empty). At login, `handler_auth_idp.go` builds the session from `globalMapping[label]`, so an empty mapping yields no `type` → `backend=::` → "Not Allowed". Not a code/persistence/host-field bug: `secret_key` is stable and the config persists fine; the admin attribute-mapping fields simply never got captured on save (only `related_backend` did). Fix is config: populate `attribute_mapping.params` keyed by the connection label `nas.blueflame47` with `{type:samba, host:nas.blueflame47, username:"{{ .user }}", password:"{{ .password }}"}` (template vars `.user`/`.password` come from the passthrough `username_and_password` form). Provided the user both an admin-UI procedure and a ready-to-paste encrypted blob (round-trip verified). Awaiting user confirmation that login now succeeds. `SAMBA_HOST` env (PR #19) still injects host at Init as a fallback/override.
- 2026-11-25 — Phase 0 started on `impl/phase0-foundations`: F-1 (CI), F-2 (unit-test seed + FakeBackend), F-3 (telemetry hard-disabled). Verified locally: `go test ./server/pkg/...` green, `go build ./server/pkg/...` CGO-free green, `coretest` vet clean.
- 2026-11-26 — OPS-5 on `impl/ops5-metrics`: `plg_handler_metrics` (Prometheus `/metrics`, dependency-free). Plugin build/vet/test green; confirmed it links into the full CGO-free `fts5` binary. First plugin — proves the `init()`+`Hooks.Register` loop end to end.
- 2026-11-26 — SEC-1 on `impl/sec1-audit-log`: `plg_audit_log` — sqlite store (modernc, CGO-free), capture middleware over the file API (reads status via the core ResponseWriter, no wrapping), 24h dedup of repeated saves, retention by age+count, config (retention_days/max_entries), and an `IAuditPlugin` viewer that overrides SimpleAudit. Build/vet/test green; links into the full `fts5` binary.
- 2026-11-30 — Testing infra: `docker/docker-compose.fork.yml` (builds the image from this fork; optional `smbtest` profile with a local Samba target) + `docs/TESTING.md`. Compose validated with `docker compose config`.
- 2026-11-26 — SEC-4 on `pr/sec4`: `plg_authorisation_rules` — per-directory `IAuthorisation` rule engine (users/paths/actions/effect, first-match-wins, configurable default). Off by default (`authorisation.enable`), reloads on config change, fails open on bad JSON (never locks out). `Ls` gates listability; write methods gate capability flags. Engine fully unit-tested; links into the `fts5` binary. Group matching + DB store deferred.
- 2026-12-01 — SMB-4 found already implemented (re-scoped, no code): live multi-user directory updates via SSE (`/api/files/watch`) + the operation journal (`journal.PublishFS`) + a frontend `EventSource`. Only gap is changes made directly on the NAS (outside Filestash), which would need SMB change-notify — deferred. **Phases 1 (security) and 2 (SMB performance) are now complete.**
- 2026-12-01 — SEC-3 on `pr/sec3`: `plg_security_ratelimit` — per-IP failed-login lockout on the session endpoints (sliding-window counter; 2xx resets, 4xx counts; lock out after N failures). Complements the existing global rate limiter + authlock kill-switch. Config `features.protection.auth_lockout*` (default on, generous). Limiter + helpers unit-tested; links into the `fts5` binary.
- 2026-12-01 — SEC-2 on `pr/sec2`: `plg_authenticate_openid` — generic OIDC (auth-code + PKCE S256, discovery + JWKS caching, ID-token signature/iss/aud/exp/nonce verification), claims exposed to attribute_mapping. Callback carries PKCE verifier/nonce/redirect_uri in an encrypted `state` (no req in Callback). Additive/off by default; no new direct deps. Unit-tested (token validation, PKCE RFC vector, state round-trip, JWK→RSA, claim mapping); links into the `fts5` binary. Needs a live IdP to validate end-to-end; refresh tokens + EC keys deferred.
- 2026-11-26 — SMB-3 on `pr/smb3`: `plg_handler_locks` — advisory lock service. In-process registry (acquire/refresh/release/list, TTL, conflict detection, bounded) behind session-aware endpoints `/api/lock` + `/api/locks` (user-independent resource keys, token-guarded). Additive/advisory — no storage enforcement, so zero regression risk. Manager + handlers + resourceKey unit-tested; links into the `fts5` binary. Editor UI wiring deferred (frontend).
- 2026-11-26 — SMB-2 on `pr/smb2`: per-session, TTL'd `Ls` cache in `plg_backend_samba` (`samba.ls_cache_seconds`, default 10s, 0 disables), invalidated by writes (Mkdir/Rm/Mv/Save/Touch) on the affected directory; `/` not cached; memory bounded. Cache/parentDir unit-tested; links into the `fts5` binary. Search index deferred; cross-session invalidation awaits SMB-4.
- 2026-11-26 — PRs #1–#4 merged to `master` (rebase, linear). SMB-1 re-scoped: discovered `plg_backend_samba` already pools sessions (5-min idle TTL, inflight-guarded eviction), so the real gap was stale-session handling. Added an idle-gated liveness probe (hot sessions untouched) + reconnect on dead sessions, behind a `samba.healthcheck` config flag (default on). Pure decision logic unit-tested; package build/test green; links into the `fts5` binary. The live probe/reconnect path still needs validation against a real NAS.
