# Buddy-SSH

Buddy-SSH is a self-hosted web SSH client: a browser terminal (Vue 3, TypeScript, xterm.js) connected over WebSocket to a Go gateway that opens the SSH session. It needs no SSH client on the user's machine.

## Status

Unfinished. It has one shared access token and no user accounts, and it is not ready for exposure to the internet. Encrypted storage of private keys and the settings page are not implemented.

## Features

- Password, private key (OpenSSH or PEM, with passphrase) and keyboard-interactive authentication.
- Several SSH sessions in tabs, with drag to reorder, pinning and keyboard shortcuts.
- Connection profiles stored in the browser (IndexedDB), with folders, tags and notes, and JSON import and export without credentials.
- Host-key fingerprint prompt on first use, and a blocked connection with a warning when a pinned key changes.
- MessagePack protocol (JSON also accepted), with TypeScript types as the source for generated Go types.

## Run with Docker Compose

```bash
git clone https://github.com/charafzellou/Buddy-SSH.git
cd Buddy-SSH
export BUDDY_SSH_TOKEN="$(openssl rand -hex 32)"
echo "$BUDDY_SSH_TOKEN"
docker compose up -d --build
```

Open `http://localhost:8443` and enter the token. The page is served by the Go server. To reach it under another address, set `BUDDY_SSH_ALLOWED_ORIGINS` to that origin and use HTTPS: browsers only provide the cryptography the app needs on HTTPS or localhost.

## Run in development

Requirements: [Bun](https://bun.sh) 1.3.14 and Go 1.26.5 (the versions used in CI).

```bash
bun install
export BUDDY_SSH_TOKEN="$(openssl rand -hex 32)"
echo "$BUDDY_SSH_TOKEN"
make dev
```

Open `http://localhost:5173` and enter the token. Vite proxies `/ws` and `/healthz` to `http://localhost:8443`; set `BUDDY_SSH_BACKEND_URL` to proxy elsewhere. `docker compose -f docker-compose.dev.yml up` runs the same two servers in containers.

To try it without a real host, start the bundled test SSH server and connect to `demo@127.0.0.1:2222`:

```bash
cd apps/backend
go run ./cmd/mock-ssh-server -user demo -password demo
```

With Docker Compose, `127.0.0.1` is the container itself, so this test server is only reachable from a backend running on the host.

## Configuration

Backend environment variables:

| Variable | Default | Purpose |
|---|---|---|
| `BUDDY_SSH_TOKEN` | required | Shared token checked on the WebSocket upgrade. Use hexadecimal or another value without spaces, commas, `/` or `=` |
| `BUDDY_SSH_ALLOWED_ORIGINS` | empty | Comma-separated exact origins; when empty, only localhost origins are accepted. `docker-compose.yml` sets `http://localhost:8443` |
| `BUDDY_SSH_PORT` | `8443` | Listen port |
| `BUDDY_SSH_TLS_CERT`, `BUDDY_SSH_TLS_KEY` | empty | PEM certificate and key files. When both are set the server serves HTTPS, otherwise plain HTTP |
| `BUDDY_SSH_MAX_CONNECTIONS` | `256` | Maximum concurrent WebSocket connections |
| `BUDDY_SSH_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `BUDDY_SSH_IDLE_TIMEOUT` | `5m` | Closes a session with no input from the user; output does not reset it |
| `BUDDY_SSH_KEEPALIVE` | `30s` | SSH keepalive interval |
| `BUDDY_SSH_READ_LIMIT` | `1048576` | Maximum WebSocket message size in bytes |
| `BUDDY_SSH_SHUTDOWN_TIMEOUT` | `30s` | Graceful shutdown timeout |

The Compose files pass only the token and the allowed origins. To use other variables, including TLS, add them to the service, and mount the certificate and key where the non-root container user can read them.

## Security

What the code does:

- The backend keeps no database and writes no credentials to disk. Passwords and private keys are sent to it for each connection, so you have to trust whoever runs it. Memory zeroing is best effort.
- Profiles do not store passwords or keys.
- The access token is typed into the page and kept in `sessionStorage` until the tab is closed or you choose "Forget token". It is not part of the built frontend.
- The WebSocket endpoint checks the token in constant time and checks the `Origin` header.
- Pinned host-key fingerprints are kept in IndexedDB and survive reloads.
- The backend sets CSP (with `style-src 'unsafe-inline'`), HSTS, frame, referrer, permissions and cross-origin headers on its own responses. The Vite development server does not.

What to keep in mind:

- Anyone holding the token can make the backend open SSH connections to any host it can reach. There is no target allowlist.
- Closing a tab or disconnecting does not currently close the backend's SSH connection; it stays open until the remote side ends it or the server stops. The connection limit counts WebSocket connections, not these.
- Traffic to the browser is unencrypted unless you configure TLS or put a TLS reverse proxy in front.
- The key that encrypts the known-host records is stored in the browser next to them, so it does not protect them from scripts running on the same origin.
- On first connection the fingerprint prompt appears after authentication has already taken place.

## Project structure

| Path | Content |
|---|---|
| `apps/frontend` | Vue 3 single-page application |
| `apps/backend` | Go gateway (`cmd/buddy-ssh`) and test SSH server (`cmd/mock-ssh-server`) |
| `packages/shared` | Protocol types and schema |
| `docker` | Dockerfile |
| `docs` | Design documents and decision records; they describe intent, which in places goes beyond the code |

[TASKS.md](TASKS.md) tracks progress: milestones M0 to M5 are marked done, M6 to M9 are open.

## Tests

```bash
make test    # Vitest (shared, frontend) and go test
make lint    # Biome and golangci-lint (install golangci-lint first)
```

## Licence

[GNU Affero General Public License v3.0](LICENSE).
