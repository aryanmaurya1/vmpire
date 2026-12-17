# vmpire — Project Guide

**vmpire** is a lightweight, single-binary virtual machine manager UI backed by a Go API server and an embedded Svelte + Vite + TypeScript frontend.

---

## Core Principles

1. **Zero bloat:** Keep dependencies minimal. Prefer Go standard library (`net/http`, `crypto/*`, `embed`) and native browser/Svelte primitives over heavy frameworks or UI kits.
2. **Product independence in UI:** Never mention `KubeVirt` anywhere in user-facing UI text, titles, or labels.
3. **Single-binary deployment:** The built frontend (`web/dist`) is embedded into the Go binary via `//go:embed web/dist` in `main.go`.
4. **Subpath-proxy safe:** Always use relative API paths (`api/...`, no leading `/`) in the frontend and `base: './'` in `web/vite.config.ts` so the app works both at `/` and behind subpath reverse proxies (e.g., `/proxy/8080/`).

---

## Repository Layout

```text
.
├── main.go                    # Entrypoint, env config, HTTP server, embedded web/dist
├── internal/
│   ├── api/
│   │   ├── auth.go            # HMAC-SHA256 cookie sessions, login/logout/me, requireAuth
│   │   └── handlers.go        # Route registration and JSON API handlers
│   └── kube/
│       └── client.go          # Kubernetes client, VM/VMI/PVC aggregation, power actions
└── web/
    ├── index.html             # Page title ("vmpire") and inline SVG data-URI favicon
    ├── vite.config.ts         # Relative base ('./') and /api dev proxy -> 127.0.0.1:8080
    └── src/
        ├── app.css            # Theme CSS variables and base element styles
        ├── App.svelte         # Main UI (auth gate, table/grid views, modal dialogs)
        └── lib/
            ├── api.ts         # Typed API client and UnauthorizedError handling
            └── theme.ts       # Dark/light theme persistence (vmpire-theme)
```

---

## Design Guide & UI Conventions

- **Theming:** All colors must use CSS custom properties (`--bg`, `--surface`, `--btn-bg`, `--border`, `--text`, `--muted`, `--green`, `--amber`, `--red`, `--blue`) defined in `web/src/app.css`, with light-mode overrides under `[data-theme='light']`.
- **Icons & Accessibility:**
  - Use inline SVGs for compact controls (theme toggle, refresh, table/grid view switcher, IP copy button, VM Start/Restart/Shutdown actions).
  - Always include descriptive `aria-label` and `title` attributes on icon-only buttons.
- **No native browser popups:** Never use `alert()`, `confirm()`, or `prompt()`. Use themed in-app modal dialogs (`role="dialog"`, `aria-modal="true"`) that support `Escape` and backdrop click to dismiss.
- **View parity:** Keep Table view and Grid view feature-equivalent using shared Svelte 5 `{#snippet}` blocks (e.g., `ipList`, `actionButtons`) so markup and behavior are never duplicated.
- **State persistence:** Persist user UI preferences in `localStorage` (`vmpire-theme`, `vmpire-view`).

---

## Backend & Security Best Practices

- **Authentication required:** Every `/api/*` endpoint must be wrapped with `s.requireAuth(...)` except `GET /api/health` and `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me`.
- **Session & credentials:**
  - Sessions use `HttpOnly`, `SameSite=Lax` cookies (`vmpire_session`) signed with HMAC-SHA256.
  - Credential checks must use constant-time comparison (`crypto/subtle.ConstantTimeCompare` over SHA-256 digests).
  - Frontend must handle `401` (`UnauthorizedError`) by clearing local VM state, stopping polling, and returning to the login view.
- **VM data aggregation (`internal/kube/client.go`):**
  - Read `CPU` and `Memory` from `VMI.spec.domain` first (handles instancetype-backed VMs), falling back to `VM.spec.template.spec.domain`.
  - Resolve boot disk size from the lowest `bootOrder` disk (or first disk) → matching `persistentVolumeClaim` / `dataVolume` → PVC capacity or requested storage.
- **Power actions:** Validate actions against an explicit allowlist (`start`, `stop`, `restart`) before calling the VM power subresource API.

---

## Configuration (Environment Variables)

| Variable | Default | Description |
| :--- | :--- | :--- |
| `LISTEN_ADDR` | `:8080` | HTTP listen address |
| `VMPIRE_USERNAME` | `admin` | Login username |
| `VMPIRE_PASSWORD` | `admin` | Login password (override in production) |
| `VMPIRE_SESSION_SECRET` | random 32 bytes | Secret for signing session cookies |

---

## Development & Build Commands

### Typecheck & Build (Production Binary)
```bash
npm --prefix web run check
npm --prefix web run build
go build -o vmpire .
```

### Local Development (Hot Reload)
Terminal 1 (API server):
```bash
VMPIRE_USERNAME=admin VMPIRE_PASSWORD=admin go run .
```
Terminal 2 (Vite dev server with `/api` proxy):
```bash
npm --prefix web run dev
```

### Commit & Repo Hygiene
- Never commit compiled binaries (`/vmpire`), `web/node_modules/`, or `web/dist/` (all excluded in `.gitignore`).
- Always run `npm --prefix web run check` and `go build -o vmpire .` before committing changes.
