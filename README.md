# rwe — Remote Workflow Engine

[![CI](https://github.com/KEBABSELLER6/rwe/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/KEBABSELLER6/rwe/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/KEBABSELLER6/rwe/graph/badge.svg)](https://codecov.io/gh/KEBABSELLER6/rwe)
[![M8ven Score](https://m8ven.ai/badge/mcp/kebabseller6-rwe-qdup8z?v=0f9fe5a8b29c740d0cf24585a9678d8d)](https://m8ven.ai/mcp/kebabseller6-rwe-qdup8z?s=readme)

Run your builds and tests on a spare machine instead of your laptop.

A coding agent edits files locally, then calls rwe to verify the change: rwe syncs the working tree
to a server on your network, runs a command (e.g. `make test`) in a fresh container there,
and returns the exit code and log. Your laptop stays free; the old box in the corner does the work.

<a href="https://kebabseller6.github.io/rwe/">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/ui-dark.png">
    <img src="docs/ui-light.png" alt="rwe web UI: the jobs list with two jobs running on two workers and one queued" width="800">
  </picture>
</a>

**[Try the live demo](https://kebabseller6.github.io/rwe/)**: the real web UI, playing a scripted run in your browser.

```
 laptop                                   box on your network
┌──────────────────────────┐   HTTP     ┌───────────────────────────────┐
│ agent ──MCP──► rwe mcp   │ ─────────► │ server ──► docker run <image> │
│          or    rwe run   │  sync,     │    workspace files mounted    │
│                          │  job, logs │    at /workspace              │
└──────────────────────────┘ ◄───────── └───────────────────────────────┘
```

## How it works

- **Sync:** the first run uploads the project as a tarball. After that the client sends a manifest of
  `path → sha256` and uploads only the changed files. Files missing from the manifest are deleted
  on the server. Git projects send tracked plus untracked, non-ignored files.
- **Pinned jobs:** each job carries the manifest hash the client synced. The server rejects the job
  if the workspace doesn't match, so a job never runs on a mix of old and new files.
- **Jobs:** queued on the server, `RWE_WORKERS` at a time (default 1), each in a new Docker or
  rootless Podman container with the workspace mounted. Logs stream back live over SSE. If the
  connection drops, the client reconnects for up to 2 minutes and carries on where it left off.
- **Agents:** `rwe mcp` is a stdio MCP server with three tools: `run` (sync, run, return status and the
  last 100 log lines), `logs` (read any part of a job's log) and `stats` (recent runs, see below).
- **Caches and artifacts:** directories listed as `caches` in `.rwe.json` are kept between jobs
  ([BENCHMARKS.md](BENCHMARKS.md)); files listed as `artifacts` come back to `.rwe/artifacts/<job>/`.
- **Web UI:** the server shows its jobs at `/ui/`: status, details, artifacts and the live log
  ([Web UI](#web-ui)).
- **Run history:** every `rwe run` and MCP `run` adds a record to `.rwe/runs.jsonl` in the project:
  command, image, workspace hash, status, and how long sync, queue, copy, run, artifacts and cleanup
  took. The newest 50 are kept. `rwe stats [-n 20]` and the MCP `stats` tool summarize them. The
  history stays on your machine; nothing is sent anywhere.

## What it is not

- **Not an agent sandbox or microVM platform.** rwe doesn't run agents. The agent stays on your
  machine; rwe only runs the commands it asks for.
- **Not a CI system.** No pipelines or triggers. It's a fast "does this pass?" loop.
- **Not a security boundary.** Containers run as the server's user with `no-new-privileges` and a
  pids limit, and they _have network access_ unless the job asks for none (`rwe run --network none`,
  or `network: "none"` in the MCP `run` tool). Treat a job as code running on the box.
- **Simple auth.** A shared token and/or OAuth2 device-code login against an OIDC provider, with one
  required group; no per-user permissions. Without either, anyone who can reach the port can run
  containers on the box.
- **No engine inside jobs.** A server can opt in to sharing its engine socket with every job
  ([Sharing the engine socket](#sharing-the-engine-socket-with-jobs)).

Known limits:

- One job per workspace at a time: a sync while its job runs gets 409. With `RWE_WORKERS` above 1,
  jobs from different workspaces run side by side, share the shared caches
  ([not every cache handles that](examples/#caches)) and each get up to `RWE_JOB_MEMORY`.
- A server restart ends running jobs with status `error`. Queued jobs are queued again, unless their
  workspace changed or is gone.
- Only the exec bit of a file is synced (files are 0644 or 0755). Symlinks are not synced; `rwe run`
  and the MCP `run` tool warn about the ones they skip.
- Artifacts: only regular files and directories come back. Globs are one level deep (`*`, `?`,
  `[a-z]`), no `**`. Locally only the latest job's artifacts are kept.
- Caches have no size cap; unused ones are deleted after `RWE_CACHE_RETENTION`. A job may list up
  to `RWE_MAX_CACHES` of them (default 8).

## Quick start

1. [Install the CLI](#install-the-cli) on your machine.
2. [Run the server](#running-the-server) on the box.
3. Point the CLI at it, then verify a project:
   ```sh
   mkdir -p ~/.config/rwe && echo '{"server": "http://box:8999"}' > ~/.config/rwe/config.json
   ```
   ```sh
   rwe run -i busybox -- uname -a
   ```
4. [Connect your agent](#connect-your-agent).

## Install the CLI

Each [release](https://github.com/KEBABSELLER6/rwe/releases) has the client for Linux and macOS
(`rwe-<os>-<arch>`), the server for Linux (`rwe-server-linux-<arch>`) and a `SHA256SUMS` file.

### Release binary

```sh
f=rwe-linux-amd64   # or rwe-linux-arm64, rwe-darwin-arm64, rwe-darwin-amd64
curl -fLO https://github.com/KEBABSELLER6/rwe/releases/latest/download/$f
curl -fLO https://github.com/KEBABSELLER6/rwe/releases/latest/download/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS   # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS
install -m 755 $f ~/.local/bin/rwe
rwe version
```

`~/.local/bin` must be on your `PATH`; macOS doesn't add it by default.

### GitHub CLI

```sh
f=rwe-linux-amd64   # or rwe-linux-arm64, rwe-darwin-arm64, rwe-darwin-amd64
gh release download -R KEBABSELLER6/rwe -p $f -p SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS   # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS
install -m 755 $f ~/.local/bin/rwe
rwe version
```

### Homebrew

```sh
brew install kebabseller6/rwe/rwe
```

### Go

```sh
go install github.com/KEBABSELLER6/rwe/cmd/rwe@latest
```

This builds into `$(go env GOPATH)/bin` (`~/go/bin` by default). To build from a clone: `make build`.

After an upgrade, restart your agent's MCP server so it picks up the new binary.

## Running the server

On a Linux box with Docker and systemd, using the files in [`deploy/`](deploy/). Download
`rwe-server-linux-<arch>` and check it as in [Release binary](#release-binary), then:

```sh
sudo useradd --system --groups docker --home-dir /var/lib/rwe --no-create-home --shell /usr/sbin/nologin rwe
sudo install -m 755 rwe-server-linux-amd64 /usr/local/bin/rwe-server
sudo install -D -m 600 deploy/server.env /etc/rwe/server.env
sudo install -m 644 deploy/rwe.service /etc/systemd/system/rwe.service
sudo systemctl daemon-reload
sudo systemctl enable --now rwe
```

Check that rwe answers (400, or 401 once a token is set):

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8999/jobs/healthcheck
```

- `rwe` is a system user; jobs run as its uid. It needs the `docker` group, which is root-equivalent
  on the box. systemd creates `/var/lib/rwe` (`RWE_DATA`) for it.
- Settings live in `/etc/rwe/server.env`: address, job memory cap, retention times
  (all settings: [examples/](examples/#config-precedence)). Restart after a change:
  `sudo systemctl restart rwe`.
- Logs: `journalctl -u rwe -f`. From your machine, `rwe run -i busybox -- true` checks the whole path.
- Upgrade: install the new `rwe-server` over the old one and restart between jobs. Queued jobs are
  queued again; running ones end with `error`.

## Auth

Without auth, anyone who can reach the port can run containers on the box. Over plain `http://`
tokens are sent in the clear, so keep rwe on a network you control or [behind TLS](#network-access).

### Shared token

Make a token, put it in `RWE_TOKEN` in `/etc/rwe/server.env` and restart:

```sh
openssl rand -hex 32
```

Then add it to `~/.config/rwe/config.json` on your machine (or set `RWE_TOKEN` there). The CLI and
`rwe mcp` send it as `Authorization: Bearer`.

```json
{ "server": "http://box:8999", "token": "<token>" }
```

### OAuth2 device code

The server accepts signed JWT access tokens from an OIDC provider, issued to one client and with one
required group. In `/etc/rwe/server.env`:

```sh
RWE_OIDC_ISSUER=https://auth.example.com/application/o/rwe/
RWE_OIDC_CLIENT_ID=rwe-cli
RWE_OIDC_GROUP=rwe_users
```

On your machine, in `~/.config/rwe/config.json`:

```json
{
  "server": "https://rwe.example.com",
  "oidc_issuer": "https://auth.example.com/application/o/rwe/",
  "oidc_client_id": "rwe-cli"
}
```

Then log in once; `rwe run` and `rwe mcp` refresh the token on their own:

```sh
rwe login
```

- The provider needs a public client with the device code grant, and the scopes
  `openid offline_access groups email`: `groups` must put the user's groups in userinfo, and
  `offline_access` gives the refresh token. Access tokens must be signed JWTs.
- `RWE_OIDC_ISSUER` must match the provider's issuer exactly, usually with a trailing `/`.
- 401 means an invalid token or one for another client (`aud`); 403 means the user isn't in the group.
  The server remembers each token's group answer for a minute.
- The token is kept in the OS keyring, or in `~/.config/rwe/token.json` (mode 600) without one.
  `rwe logout` forgets it. A static token, when set, wins over the login, so CI and headless machines
  can keep using `RWE_TOKEN`.
- A `.rwe.json` with `token`, `server` or `oidc_*` is an error, since project files get committed.

## Web UI

Open the server in a browser: `/` goes to `/ui/`, the list of jobs (newest first, filter by status
or workspace). A job's page has its details, artifacts to download and its log, live while it runs.
The [live demo](https://kebabseller6.github.io/rwe/) shows it with scripted jobs.

With auth on, the UI asks you to log in first:

- **Token:** paste `RWE_TOKEN` (or any token the API accepts).
- **OIDC:** with `RWE_OIDC_ISSUER` set, "log in with OIDC" signs you in with the provider. It uses the
  same client and group as `rwe login`. Add `https://<rwe host>/ui/callback` to the client's redirect
  URIs and allow the authorization code grant (with PKCE; it stays a public client, no secret).
  Some providers refuse `http://localhost` redirect URIs; for a local test use
  `http://127.0.0.1:8999/ui/callback` and open the UI on `127.0.0.1`.

The login sets a session cookie for 7 days. It only works for reading (pages, the job list, logs and
artifacts); anything that changes state still needs a Bearer token. A server restart logs everyone out.
Behind a TLS proxy, pass `X-Forwarded-Proto: https` so the cookie is marked `Secure` and the OIDC
redirect URI uses `https`.

## Network access

Even with auth, only your network should reach rwe. Either firewall the port:

```sh
sudo ufw allow from 192.168.1.0/24 to any port 8999
```

Or bind `RWE_ADDR` to an address only a reverse proxy reaches and let the proxy add TLS and an IP
allowlist. [`deploy/traefik.yml`](deploy/traefik.yml) is a Traefik file-provider route for that, with
rwe on the Docker bridge gateway (`172.18.0.1:8999`) and a Tailscale allowlist. Log streaming is plain
SSE and passes through as is. The client then uses `{"server": "https://rwe.example.com"}`.

## Private images

Log in once as `rwe`, with `DOCKER_CONFIG` inside its data dir (the unit hides home dirs). Use a
read-only token, e.g. `read:packages` for ghcr.io:

```sh
sudo -u rwe mkdir -m 700 /var/lib/rwe/docker
sudo -u rwe env DOCKER_CONFIG=/var/lib/rwe/docker docker login ghcr.io -u <user>
```

Then uncomment `DOCKER_CONFIG` in `/etc/rwe/server.env` and restart. Credentials stay on the box;
jobs don't mount that directory. With Podman, see [Rootless Podman](#rootless-podman).

## Rootless Podman

Jobs run under the `rwe` user's own Podman, so `rwe` needs no `docker` group and nothing on the box
runs as root for it. Set up the user, then add the systemd drop-in [`deploy/podman.conf`](deploy/podman.conf):

```sh
sudo useradd --system --home-dir /var/lib/rwe --no-create-home --shell /usr/sbin/nologin rwe   # no docker group
grep . /etc/subuid   # pick a 65536-id range after the last one
sudo usermod --add-subuids 231072-296607 --add-subgids 231072-296607 rwe
sudo loginctl enable-linger rwe   # keeps /run/user/$(id -u rwe) and rwe's cgroup across reboots
sudo install -D -m 644 deploy/podman.conf /etc/systemd/system/rwe.service.d/podman.conf   # replace 999 with $(id -u rwe)
```

Set `RWE_ENGINE=podman` in `/etc/rwe/server.env`, then:

```sh
sudo systemctl daemon-reload && sudo systemctl restart rwe
```

- The drop-in turns off `NoNewPrivileges` for the server (Podman needs the setuid `newuidmap` to set up
  rwe's user namespace) and hides home dirs except `/run/user/<uid>`. Jobs still get `no-new-privileges`.
- Jobs run as root (`--user 0:0`, even when the image sets a `USER`); on the box that is the unprivileged
  `rwe` user, and files land owned by `rwe`. Tools that refuse root (e.g. `initdb`) don't run, npm and
  pip print warnings.
- Use full image names (`docker.io/library/node:26`): Podman resolves short names only through its alias list.
- Images live in `/var/lib/rwe/.local/share/containers`, next to rwe's data.
- Private images: Podman ignores `DOCKER_CONFIG`, and its default login file under `/run/user` is gone
  after a reboot. Log in to a file in the data dir, then point `REGISTRY_AUTH_FILE` in
  `/etc/rwe/server.env` at it:
  ```sh
  cd /tmp && sudo -H -u rwe XDG_RUNTIME_DIR=/run/user/$(id -u rwe) podman login --authfile /var/lib/rwe/containers/auth.json ghcr.io -u <user>
  ```

## Sandboxed runtimes

Jobs run under the engine's default runtime (runc), so a normal Docker install works as is. To run
them under [gVisor](https://gvisor.dev) or [Kata Containers](https://katacontainers.io) instead,
register the runtime with the engine and set `RWE_RUNTIME` to its name, e.g. `runsc` or `kata`.

## Sharing the engine socket with jobs

Off by default. Tools like Testcontainers start their own containers and need the engine's socket.
`RWE_ENGINE_SOCKET` in `/etc/rwe/server.env` mounts that socket into **every** job at
`/var/run/docker.sock`, where Docker clients look by default. The server logs a warning at startup.

**This is your call as the box's admin; rwe doesn't make it safe.** Any job, so anyone who can run
one, can start containers and mount any host path the engine can reach. With Docker that is root on
the box. With rootless Podman it is everything the `rwe` user can do, which includes every workspace,
cache and job log.

- Docker: `RWE_ENGINE_SOCKET=/var/run/docker.sock`. Jobs also get the socket's group (`--group-add`),
  since they run as `rwe`, whose main group isn't `docker`.
- Rootless Podman: turn on rwe's API socket, then `RWE_ENGINE_SOCKET=/run/user/999/podman/podman.sock`
  (999 is `id -u rwe`). Job root is `rwe`, which owns the socket, so no group is needed.
  ```sh
  sudo systemctl --user -M rwe@ enable --now podman.socket
  ```
- Docker with a host firewall: tools like Testcontainers reach a sibling's published port on the
  `docker0` gateway IP, which goes through the host's INPUT chain, so a default-deny firewall drops it
  and the job times out waiting for the container. Allow Docker's published port range
  (`sysctl net.ipv4.ip_local_port_range`, usually 32768–60999) in from `docker0`, and remove the rule
  when you turn the socket off:
  ```sh
  sudo ufw allow in on docker0 proto tcp to any port 32768:60999 comment 'rwe jobs -> sibling containers'
  ```
- Containers a job starts are siblings, not children: rwe doesn't label them, and neither its startup
  cleanup nor a job timeout removes them. Testcontainers removes its own (Ryuk); for anything else,
  clean up in the job.
- `RWE_JOB_MEMORY` and the job's CPU limit cover the job's container only, not the siblings it starts.
- Jobs reach sibling containers over the engine's network, so not with `--network none`.

## Connect your agent

Your machine needs the CLI and `~/.config/rwe/config.json` ([Quick start](#quick-start)). Write that
file yourself when it holds a token, so the token stays out of the agent's context.

### Let your agent set it up

Paste this into your agent from the project's root:

```text
Set up rwe for this project, following https://github.com/KEBABSELLER6/rwe/blob/main/examples/README.md:
pick the image and caches for this project's stack in .rwe.json, register the rwe MCP server, add the
AGENTS.md snippet to this project's agent instructions, then check the setup with `rwe run -- <the
project's test command>`. The CLI and ~/.config/rwe/config.json are already set up; don't read or
change the config file.
```

Restart the agent afterwards so it loads the MCP server.

### By hand

In the project's root:

1. Add a `.rwe.json` with the image and caches ([examples per stack](examples/#caches)):
   ```json
   { "image": "golang:1.27", "caches": ["/tmp/.cache/go-build"] }
   ```
2. Register the MCP server, for yourself only (or commit [`examples/.mcp.json`](examples/.mcp.json) for the team):
   ```sh
   claude mcp add rwe -- rwe mcp
   ```
3. Add [`examples/AGENTS.md`](examples/AGENTS.md) to the project's `CLAUDE.md` or `AGENTS.md`, so the
   agent verifies remotely instead of locally.
4. Check it:
   ```sh
   rwe run -- make test
   ```

### Projects with subfolders

The MCP `run` tool takes a `dir`, e.g. `apps/api`, to run the command in that subfolder instead of
starting it with `cd`. The whole project is still synced, so the command can reach files above it,
and `.rwe.json`, caches and artifact paths stay relative to the project root. There is one
`.rwe.json` per project: for a part that needs another image, the agent passes `image` too, and the
caches of all parts go in the root `.rwe.json`. `rwe stats` shows the `dir` in front of the command.

## Troubleshooting

- **`rwe version` shows the old version:** an older `rwe` comes first on `PATH` (`which -a rwe` lists
  them all), or your shell remembers where it found `rwe` before (`hash -r`, or open a new shell).
- **The MCP `run` tool fails after an upgrade** (401, or sync errors like "missing or negative size"):
  the agent still runs the old `rwe mcp`. Restart the agent or its MCP server.
- **A missing command exits 1 instead of 127:** that's Podman (its init logs `failed to exec pid1`);
  Docker exits 127 like a shell.
- **Running Podman by hand as `rwe`** needs a directory it can read and its runtime dir:
  ```sh
  cd /tmp && sudo -H -u rwe XDG_RUNTIME_DIR=/run/user/$(id -u rwe) podman images
  ```
- **`rwe login` fails with 404 on the device page:** check the provider still has a device code flow
  set up; a provider update can reset it.
- **"not logged in, run rwe login" although you logged in:** the OS keyring may be locked or out of
  reach (e.g. over SSH, or in a process started without your desktop session's D-Bus), and rwe can't
  tell that apart from no login. Unlock the keyring, or run `rwe` from your desktop session. If
  `rwe login` says the token was saved in `~/.config/rwe/token.json (no OS keyring available)`, it
  went to the file instead and works from there. Headless machines can use a [shared token](#shared-token).
- **Every request gets 401 with OIDC:** the provider issues opaque access tokens; rwe needs signed JWTs.
  In the UI this shows as "provider returned an invalid token" after the OIDC login.
- **The OIDC login in the UI fails at the provider with a redirect URI error:** the redirect URI must
  match exactly, scheme and host included. rwe builds it from the address in your browser's URL bar
  and `X-Forwarded-Proto`.
- **Testcontainers times out waiting for its container:** see the firewall note in
  [Sharing the engine socket](#sharing-the-engine-socket-with-jobs).

## Development

```sh
make test    # go test -race ./...; e2e/ and Docker runner tests skip without Docker
make vet
goreleaser release --snapshot --clean   # release assets + SHA256SUMS in dist/
```
