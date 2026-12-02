# Testing this fork with Docker

A one-command way to build and run **this fork** (`boulder47/filestash`) and
exercise the features added in the roadmap. See `TRACKER.md` for what's included.

## Prerequisites
- Docker + the Compose plugin, with normal outbound network (the image build
  runs `go generate`, which fetches a web asset from `cdnjs`).

## Quick start

```bash
docker compose -f docker/docker-compose.fork.yml up --build
```

Open <http://localhost:8334> and complete the one-time admin setup at `/admin`.

> The Dockerfile **clones the repo inside the image**, so it builds whatever is
> pushed to the fork branch in the build args — **not** your local working tree.
> Push first, then build. To test another branch, edit `GIT_BRANCH` in
> `docker/docker-compose.fork.yml` (default `master`).

### Rebuilding to pick up new commits (important)

The Dockerfile's `git clone` layer is **cached**, so a plain `up --build` can
reuse stale code. Force a clean clone when you want the latest commits:

```bash
docker compose -f docker/docker-compose.fork.yml build --no-cache app
docker compose -f docker/docker-compose.fork.yml up -d
```

Your config/state lives in an **external, pinned** volume
(`docker_filestash_state`), so it is **not** touched by rebuilds and is **not**
deleted by `docker compose down -v`. On a brand-new host, create it once before
the first `up`:

```bash
docker volume create docker_filestash_state
```

After rebuilding, **hard-reload the browser** (Ctrl/Cmd+Shift+R) or use a
private window — Filestash registers a service worker that caches the frontend.

Equivalent plain build, if you prefer:

```bash
docker build --build-arg GIT_REPO=https://github.com/boulder47/filestash \
  --build-arg GIT_BRANCH=master -f docker/Dockerfile -t filestash-fork docker/
docker run --rm -p 8334:8334 -v docker_filestash_state:/app/data/state filestash-fork
```

## Feature checks

### OPS-5 — Prometheus metrics (no setup)
```bash
curl -s http://localhost:8334/metrics | head
```
Expect `filestash_http_requests_total`, `go_goroutines`, etc.

### SEC-1 — audit log (on by default)
Do a few file operations (create folder, upload, delete), then open the admin
console's **audit** view — entries show action/user/path. Tune
`audit.retention_days` / `audit.max_entries` in admin config. Repeated saves of
the same file by the same user collapse to one entry per 24h.

### F-3 — telemetry is hard-disabled
No outbound request to `downloads.filestash.app` is possible regardless of the
`log.telemetry` setting (compile-time constant). Safe to leave as-is.

### SMB-1 / SMB-2 — pooled-session reconnect + listing cache
Connect a **Samba** backend (admin → or the login form) to your NAS
(`nas.blueflame47`) using passthrough as in your `config.json`. Then:
- **SMB-2 cache:** browse a directory, re-enter it quickly — the second listing
  is served from the per-session cache (default 10s). Your own create/delete/
  rename/upload invalidate it immediately. Tune/disable with
  `samba.ls_cache_seconds` (0 disables).
- **SMB-1 reconnect:** browse, leave the session idle past the SMB server's idle
  timeout (or briefly restart the share), then browse again — it should
  reconnect transparently instead of erroring. Kill-switch:
  `samba.healthcheck=false`.

### SEC-4 — per-directory authorisation (off by default)
In admin config set `authorisation.enable=true` and add rules, e.g.:
```json
[{"users":["alice"],"paths":["/finance"],"actions":["*"],"effect":"deny"},
 {"users":["*"],"paths":["/public"],"actions":["read"],"effect":"allow"}]
```
First match wins; no match falls back to `authorisation.default` (default
`allow`). Invalid JSON **fails open** (enforcement disabled + a log warning), so
it can't lock anyone out. A read-only decision yields a read-only view.

### SMB-3 — advisory locks (endpoints only; no UI yet)
Additive endpoints `GET/POST/PUT/DELETE /api/lock` and `GET /api/locks` (require
an authenticated session). They coordinate edits but enforce nothing at the
storage layer. Wiring the editor to use them is a future frontend task.

## Optional: a throwaway SMB target (no NAS needed)

```bash
docker compose -f docker/docker-compose.fork.yml --profile smbtest up --build
```

This also starts a local Samba server. In Filestash, add a Samba backend with
host `samba`, username `test`, password `testpass`, share `share`. Use it to
exercise SMB-2 invalidation and (by restarting the `samba` container) SMB-1
reconnect, without touching production. (The SMB image config may need adjusting
for your platform; your NAS remains the real validation target.)

## Cleanup
```bash
docker compose -f docker/docker-compose.fork.yml --profile smbtest down -v
```
