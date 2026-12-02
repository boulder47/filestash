# Plugin Authoring Guide

A practical, copy-pasteable guide to writing server-side plugins for this fork.
It complements `ASSESSMENT.md` §1–2 (the high-level architecture) and is grounded
in the plugins this fork actually ships (`plg_handler_metrics`, `plg_handler_health`,
`plg_audit_log`, `plg_authorisation_rules`, `plg_authenticate_openid`, …).

> Scope: the Go backend under `server/`. Frontend assets are plain ES modules
> served from `public/assets/` and are not covered here.

---

## 1. Mental model

A plugin is **one self-contained Go package** under `server/plugin/`. It becomes
part of the server the moment it is *blank-imported* into
`server/plugin/index.go`:

```go
// server/plugin/index.go
import (
    _ "github.com/mickael-kerjean/filestash/server/plugin/plg_handler_metrics"
)
```

The blank import runs the package's `func init()`, which is where the plugin
registers itself. Nothing else is needed — there is no manifest, no reflection,
no config file. Load order follows the (alphabetical) import list; don't depend
on it.

Two registration styles:

| You are adding… | Call in `init()` |
|-----------------|------------------|
| A storage backend (`sftp`, `s3`, `samba`, …) | `Backend.Register("id", impl{})` |
| Anything else (endpoint, auth, authz, audit, middleware, thumbnailer, …) | `Hooks.Register.X(...)` |

---

## 2. Anatomy of a package

```
server/plugin/plg_handler_example/
├── index.go          # package + init() + registration
├── example.go        # (optional) implementation split out
└── index_test.go     # tests (this fork keeps tests in-repo)
```

Every plugin dot-imports the `common` facade, which re-exports the pieces you
need (`App`, `Hooks`, `Backend`, `Config`, `Log`, `Form`/`FormElement`, the
`SendSuccessResult`/`SendErrorResult` helpers, `NewError`, …):

```go
package plg_handler_example

import (
    . "github.com/mickael-kerjean/filestash/server/common"
)
```

For HTTP endpoints you'll usually also dot-import the middleware facade:

```go
    . "github.com/mickael-kerjean/filestash/server/middleware"
```

> Prefer the `common` / `middleware` facades over reaching into `server/pkg/*`
> directly — they are the stable surface for plugin authors.

---

## 3. Extension points (`Hooks.Register.*`)

The full registry lives in `server/pkg/kernel/plugin.go`. The ones you'll reach
for most:

| Method | Signature (abridged) | Use it for |
|--------|----------------------|------------|
| `HttpEndpoint` | `func(*mux.Router) error` | Add REST endpoints |
| `Middleware` | `func(HandlerFunc) HandlerFunc` | Wrap every request (metrics, headers) |
| `AuthenticationMiddleware` | `(id string, IAuthentication)` | A login / IdP method |
| `AuthorisationMiddleware` | `(IAuthorisation)` | Per-user / per-path access rules |
| `AuditEngine` | `(IAuditPlugin)` | Receive an audit record per request |
| `Thumbnailer` | `(mimeType string, IThumbnailer)` | Generate previews for a MIME type |
| `SearchEngine` | `(ISearch)` | Replace the search implementation |
| `Metadata` | `(IMetadata)` | Attach metadata to files |
| `ProcessFileContentBeforeSend` | `func(io.ReadCloser, *App, …) (io.ReadCloser, bool, error)` | Transform bytes on download |
| `Static` / `StaticPatch` / `CSS` / `XDGOpen` / `Favicon` | — | Inject frontend assets |
| `Starter` | `func(context.Context, *mux.Router)` | Own the HTTP listener (used by `plg_starter_http`) |
| `Onload` / `OnQuit` / `OnConfig` | `func()` | Lifecycle callbacks (startup, shutdown, config change) |

---

## 4. Walkthrough: an admin-only JSON endpoint

This is the whole shape of a real plugin (modelled on `plg_handler_health`):

```go
package plg_handler_example

import (
    "net/http"

    . "github.com/mickael-kerjean/filestash/server/common"
    . "github.com/mickael-kerjean/filestash/server/middleware"

    "github.com/gorilla/mux"
)

func init() {
    Hooks.Register.HttpEndpoint(func(r *mux.Router) error {
        m := []Middleware{ApiHeaders, AdminOnly, SecureOrigin, PluginInjector}
        r.HandleFunc(
            WithBase("/example/ping"),
            NewMiddlewareChain(handlePing, m),
        ).Methods("GET")
        return nil
    })
}

func handlePing(app *App, res http.ResponseWriter, req *http.Request) {
    SendSuccessResult(res, map[string]interface{}{"pong": true})
}
```

Key points:

- **`WithBase(path)`** prefixes the configured base URL — always use it so the
  plugin works when Filestash is mounted under a sub-path.
- **`NewMiddlewareChain(handler, []Middleware{...})`** composes the gate. Pick
  the right gate (next section).
- The handler takes `(*App, http.ResponseWriter, *http.Request)` — the `App`
  carries `Session`, `Backend`, `Share`, `Authorization`, etc.
- **`SendSuccessResult` / `SendErrorResult(res, NewError(msg, code))`** are the
  response helpers. Success emits `{"status":"ok","result":…}` (pretty-printed —
  watch for whitespace if you assert on the body in tests).

### Middleware gates

Composed left-to-right by `NewMiddlewareChain`. Common ones from the
`middleware` facade:

| Gate | Effect |
|------|--------|
| `ApiHeaders` | Sets JSON/CORS headers |
| `SecureHeaders` / `SecureOrigin` | CSRF / origin checks |
| `AdminOnly` | Requires an authenticated admin |
| `LoggedInOnly` | Requires a logged-in session (`ctx.Backend != nil`) |
| `SessionStart` | Resolves `ctx.Session` + `ctx.Backend` from the request |
| `PluginInjector` | Lets other plugins decorate the response |

Rule of thumb: **admin/ops endpoints** → `{ApiHeaders, AdminOnly, SecureOrigin,
PluginInjector}`; **file-scoped endpoints** → a chain that includes
`SessionStart` + `LoggedInOnly` so `ctx.Backend` is populated.

---

## 5. Config & the admin form

Register config keys lazily via `Config.Get("dotted.key")` inside a `Schema`
callback. The schema both declares the admin-form field and its default:

```go
func enabled() bool {
    return Config.Get("features.example.enable").Schema(func(f *FormElement) *FormElement {
        if f == nil { f = &FormElement{} }
        f.Name = "enable"
        f.Type = "enable"          // enable | string | text | password | number | select | boolean
        f.Target = []string{}      // ids of fields this one reveals when on
        f.Default = false
        f.Description = "Turn on the example feature"
        return f
    }).Bool()
}
```

Read values with `.Bool()`, `.String()`, `.Int()`, `.Interface()`. For this
fork, **default every new feature to off/inert** (see §9). React to admin
changes with `Hooks.Register.OnConfig(func(){ /* reload */ })`.

---

## 6. Implementing the core interfaces

All interfaces live in `server/pkg/core` (re-exported through `common`).

**Backend** (`IBackend`) — register with `Backend.Register`:

```go
func init() { Backend.Register("example", ExampleBackend{}) }

type ExampleBackend struct{ /* connection state */ }

func (b ExampleBackend) Init(params map[string]string, app *App) (IBackend, error) { … }
func (b ExampleBackend) LoginForm() Form { … }                 // fields shown at connect time
func (b ExampleBackend) Ls(path string) ([]os.FileInfo, error) { … }
func (b ExampleBackend) Cat(path string) (io.ReadCloser, error) { … }
func (b ExampleBackend) Save(path string, r io.Reader) error   { … }
func (b ExampleBackend) Mkdir(path string) error               { … }
func (b ExampleBackend) Rm(path string) error                  { … }
func (b ExampleBackend) Mv(from, to string) error              { … }
func (b ExampleBackend) Stat(path string) (os.FileInfo, error) { … }
func (b ExampleBackend) Touch(path string) error               { … }
```

> The `LoginForm()` spec is **also** the source the admin UI uses to build the
> attribute-mapping form for passthrough auth. Don't treat its fields as
> login-only cosmetics — removing/renaming one changes what passthrough can map.
> (This bit the `samba` host field once; see the tracker changelog.)

**Authentication** (`IAuthentication`): `Setup() Form`, `EntryPoint(...)`,
`Callback(...) (map[string]string, error)` — the returned map is what
`attribute_mapping` templates against. See `plg_authenticate_openid`.

**Authorisation** (`IAuthorisation`): `Ls/Cat/Mkdir/Rm/Mv/Save/Touch(ctx *App,
path string) error` — return a non-nil error to deny. **Fail open** on your own
internal errors (bad config) so a plugin bug never locks everyone out; see
`plg_authorisation_rules`.

**Audit** (`IAuditPlugin`): receives a record per request; `plg_audit_log`
stores them in sqlite and overrides the default `SimpleAudit` viewer.

---

## 7. Storage note: sqlite without CGO

Plugins that persist data (`plg_audit_log`, `plg_widget_recent`) open sqlite via
`sql.Open("sqlite3", …)`. The driver is registered by `server/pkg/sqlite`:
`modernc` (pure Go) in CGO-free builds, `mattn` under CGO. Just import for side
effects and open the DB under `GetAbsolutePath(DB_PATH, "yourplugin.db")`; both
build modes work.

---

## 8. Building & registering

1. Add the blank import to `server/plugin/index.go` (keep it alphabetical).
2. Build the package in isolation while iterating:
   ```bash
   go build ./server/plugin/plg_handler_example/
   go vet   ./server/plugin/plg_handler_example/
   go test  ./server/plugin/plg_handler_example/
   ```
3. Verify it links into the real server binary (CGO-free, fts5):
   ```bash
   CGO_ENABLED=0 go build --tags fts5 -o /tmp/filestash.bin cmd/main.go
   ```

**Sandbox / offline caveat:** a full `go generate ./server/...` fetches the
console plugins' web assets (xterm) from a CDN. Where that egress is blocked,
verify the link by temporarily swapping `plg_image_c`→`plg_image_golang` and
dropping the `plg_handler_console`/`plg_widget_console` imports, then build —
and restore `index.go` afterwards. CI (GitHub Actions) has network and does the
real generate+build; see `.github/workflows/ci.yml`.

---

## 9. Conventions & gotchas for this fork

- **Default off.** New features ship inert (`features.*.enable` default `false`)
  so nothing changes for existing deployments until an admin opts in.
- **No external callouts by default.** This is an internal, telemetry-disabled
  deployment. Telemetry is hard-disabled (`telemetryDisabled` in
  `server/pkg/middleware/telemetry.go`). If a feature can call out (e.g. the
  recent widget's optional AI search → OpenAI), it must be default-off and
  documented; prefer pointing such things at on-prem services.
- **Never `os.Exit` from a plugin.** It kills the whole server (the stock
  license loader does this on bad input). Degrade gracefully and return errors.
- **Keep it additive.** The merged plugins are self-contained and reversible —
  a single import line in/out. Avoid editing shared core paths unless the
  feature genuinely requires it (e.g. OPS-2's `cp` endpoint), and when you do,
  guard behaviour so the default path is unchanged.
- **Test with `FakeBackend`.** `server/pkg/core/coretest.FakeBackend` is an
  in-memory `IBackend` for table tests without a live NAS. Add new test
  packages to the `go test …` line in `.github/workflows/ci.yml`.
- **Response bodies are pretty-printed.** `SendSuccessResult` emits spaced JSON
  (`"granted": true`); assert accordingly.

---

## 10. Checklist for a new plugin

- [ ] Package under `server/plugin/plg_<area>_<name>/` with `func init()`.
- [ ] Registered via `Hooks.Register.X` or `Backend.Register`.
- [ ] Config keys declared with sane, **off-by-default** schema.
- [ ] Endpoints use `WithBase()` + the right middleware gate.
- [ ] No `os.Exit`, no un-opted external callouts.
- [ ] Unit tests (use `FakeBackend` where a backend is involved).
- [ ] Blank import added to `server/plugin/index.go` (alphabetical).
- [ ] Builds in isolation **and** links into the `fts5` binary.
- [ ] Test package added to CI; tracker/changelog updated.
