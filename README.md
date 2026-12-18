# vmpire

<p align="left">
  <img src="web/public/icon.svg" alt="vmpire logo" width="64" height="64">
</p>

vmpire is a lightweight virtual machine manager with a Go API server and an embedded Svelte web UI. It runs as a single binary and provides a simple dashboard for viewing and controlling virtual machines in a Kubernetes cluster.

## Features

- Single-binary deployment (frontend assets embedded in the Go binary)
- Session-based login with signed `HttpOnly` cookies
- VM list with table and grid views, search, and namespace filtering
- VM information page (overview, compute sizing, network interfaces, storage/disks, conditions, labels, and default cloud-init login)
- Embedded **noVNC** WebSocket console tab on the VM information page
- VM actions: start, restart, shutdown, edit (`runStrategy`, vCPUs, memory, hostname, labels), and delete
- **VM Protection** toggle (`vmpire.io/protected`) to prevent accidental edits or deletion (password-protected to unlock; protected VMs are sorted first in the list)
- **Quick Provision Templates** (`Mini`, `Small`, `Medium` QCOW2 cloud images: Alpine 3.21, Debian 12, Ubuntu 24.04, AlmaLinux 9, Rocky Linux 9) with editable `<distroname>-<funny-name>` defaults, a fixed generated MAC address for stable IPs across reboots, customizable vCPUs, memory, disk size, networking (Pod Masquerade, Pod Bridge, or Multus network dropdown), and optional root SSH password setup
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
- `GET /api/vms/{namespace}/{name}` - get detailed VM info
- `PATCH /api/vms/{namespace}/{name}` - update VM configuration (`runStrategy`, `cpu`, `memory`, `hostname`, `labels`)
- `DELETE /api/vms/{namespace}/{name}` - delete VM
- `POST /api/vms/{namespace}/{name}/protect` - enable/disable VM protection (disabling requires password)
- `GET /api/vms/{namespace}/{name}/vnc` - WebSocket VNC console proxy
- `POST /api/vms/{namespace}/{name}/{action}` - VM action (`start`, `stop`, `restart`)
- `GET /api/templates` - list preset QCOW2 VM templates
- `GET /api/networks` - list available Multus networks (`namespace/name`)
- `POST /api/vms` - provision a new VM from a template

## Kubernetes Deployment

Build and push the container image using the multi-stage [Dockerfile](Dockerfile):

```bash
docker build -t aryanmaurya1/vmpire:latest .
docker push aryanmaurya1/vmpire:latest
```

Create the auth secret and apply [deploy/vmpire.yaml](deploy/vmpire.yaml):

```bash
kubectl create secret generic vmpire-auth -n kube-system \
  --from-literal=VMPIRE_USERNAME=admin \
  --from-literal=VMPIRE_PASSWORD=change-me \
  --from-literal=VMPIRE_SESSION_SECRET="$(openssl rand -hex 32)"

kubectl apply -f deploy/vmpire.yaml
```

## Security Notes

- Use a strong `VMPIRE_PASSWORD` and set a stable `VMPIRE_SESSION_SECRET` in production.
- Session cookies are `HttpOnly` and `SameSite=Lax`.
- Credentials are compared using constant-time comparison.
- Serve behind HTTPS when exposed outside a trusted local network.

## Project Structure

```text
.
├── main.go                  # Server entrypoint and embedded frontend
├── Dockerfile               # Multi-stage container build
├── deploy/
│   └── vmpire.yaml          # Kubernetes RBAC, Deployment, Service, and Ingress
├── internal/
│   ├── api/                 # HTTP handlers, auth, and VNC WebSocket proxy
│   └── kube/                # Kubernetes/KubeVirt client logic
└── web/                     # Svelte + Vite frontend (including noVNC console)
```

## License

No license file is included in this repository yet.
