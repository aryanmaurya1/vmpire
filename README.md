<p align="center">
  <img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'%3E%3Crect width='64' height='64' rx='14' fill='%230f1117'/%3E%3Cpath d='M16 18l16 28 16-28' fill='none' stroke='%233b82f6' stroke-width='7' stroke-linecap='round' stroke-linejoin='round'/%3E%3Cpath d='M25 22l3 8 4-8 4 8 3-8' fill='none' stroke='%23ef4444' stroke-width='3' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E" alt="vmpire logo" width="96" height="96" />
</p>

# vmpire

vmpire is a lightweight virtual machine manager with a Go API server and an embedded Svelte web UI. It runs as a single binary and provides a simple dashboard for viewing and controlling virtual machines in a Kubernetes cluster.

## Features

- Single-binary deployment (frontend assets embedded in the Go binary)
- Session-based login with signed `HttpOnly` cookies
- VM list with table and grid views
- VM actions: start, restart, shutdown
- Runtime details: status, node, IP addresses, CPU, memory, disk
- Light/dark theme toggle
- Works behind subpath reverse proxies (relative API/base paths)

## Requirements

- Go (matching the version in `go.mod`)
- Node.js + npm (for building the frontend)
- Access to a Kubernetes cluster with the required VM resources available
- Cluster credentials via in-cluster config or a kubeconfig (`KUBECONFIG` / `~/.kube/config`)

## Configuration

Configure the server with environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `LISTEN_ADDR` | `:8080` | HTTP listen address |
| `VMPIRE_USERNAME` | `admin` | Login username |
| `VMPIRE_PASSWORD` | `admin` | Login password (change in production) |
| `VMPIRE_SESSION_SECRET` | random (per process) | Secret used to sign session cookies |

If `VMPIRE_PASSWORD` is not set, the server falls back to `admin` and logs a warning.

## Build

Build the frontend, then build the Go binary:

```bash
npm --prefix web install
npm --prefix web run build
go build -o vmpire .
```

Run the binary:

```bash
VMPIRE_USERNAME=admin VMPIRE_PASSWORD=change-me ./vmpire
```

Then open `http://localhost:8080`.

## Development

Run the API server:

```bash
VMPIRE_USERNAME=admin VMPIRE_PASSWORD=admin go run .
```

In another terminal, run the Vite dev server (proxies `/api` to `127.0.0.1:8080`):

```bash
npm --prefix web install
npm --prefix web run dev
```

## Checks

```bash
npm --prefix web run check
go build -o vmpire .
```

## API

All API routes except health/login/logout/me require an authenticated session.

- `GET /api/health` - health check
- `POST /api/auth/login` - login (`{"username":"...","password":"..."}`)
- `POST /api/auth/logout` - logout
- `GET /api/auth/me` - current session
- `GET /api/vms?namespace=<optional>` - list VMs
- `POST /api/vms/{namespace}/{name}/{action}` - VM action (`start`, `stop`, `restart`)

## Security Notes

- Use a strong `VMPIRE_PASSWORD` and set a stable `VMPIRE_SESSION_SECRET` in production.
- Session cookies are `HttpOnly` and `SameSite=Lax`.
- Credentials are compared using constant-time comparison.
- Serve behind HTTPS when exposed outside a trusted local network.

## Project Structure

```text
.
├── main.go                  # Server entrypoint and embedded frontend
├── internal/
│   ├── api/                 # HTTP handlers and auth
│   └── kube/                # Kubernetes/KubeVirt client logic
└── web/                     # Svelte + Vite frontend
```

## License

No license file is included in this repository yet.
