# rwe — Remote Workflow Engine

[![CI](https://github.com/KEBABSELLER6/rwe/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/KEBABSELLER6/rwe/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/KEBABSELLER6/rwe/graph/badge.svg)](https://codecov.io/gh/KEBABSELLER6/rwe)

Run your builds and tests on a spare machine instead of your laptop.

A coding agent edits files locally, then calls rwe to verify the change: rwe syncs the working tree
to a server on your network, runs a command (e.g. `make test`) in a fresh Docker container there,
and returns the exit code and log. Your laptop stays free; the old box in the corner does the work.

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
- **Jobs:** one at a time, queued on the server, each in a new container with the workspace mounted.
  Logs stream back live over SSE. If the connection drops, the client reconnects for up to 2 minutes
  and carries on where it left off.
- **Agents:** `rwe mcp` is a stdio MCP server with three tools: `run` (sync, run, return status and the
  last 100 log lines), `logs` (read any part of a job's log) and `stats` (recent runs, see below).
- **Run history:** every `rwe run` and MCP `run` adds a record to `.rwe/runs.jsonl` in the project:
  command, image, workspace hash, status, and how long sync, queue, copy, run, artifacts and cleanup
  took. The newest 50 are kept. `rwe stats [-n 20]` and the MCP `stats` tool summarize them. The
  history stays on your machine; nothing is sent anywhere.

## Quick start

```sh
make build                             # bin/server and bin/rwe
bin/server -addr :8999 -data ./data   # on the box, needs Docker
echo '{"server": "http://box:8999"}' > ~/.config/rwe/config.json   # on the laptop
bin/rwe run -- make test               # this repo verifying itself
```

Hooking it up to an agent, config files and precedence: see [`examples/`](examples/).

## Install

Each [release](https://github.com/KEBABSELLER6/rwe/releases) has the client for Linux and macOS
(`rwe-<os>-<arch>`), the server for Linux (`rwe-server-linux-<arch>`) and a `SHA256SUMS` file.
Download, check, install:

```sh
f=rwe-linux-amd64   # or rwe-linux-arm64, rwe-darwin-arm64, rwe-darwin-amd64
curl -fLO https://github.com/KEBABSELLER6/rwe/releases/latest/download/$f
curl -fLO https://github.com/KEBABSELLER6/rwe/releases/latest/download/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS   # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS
install -m 755 $f ~/.local/bin/rwe
rwe version
```

With the GitHub CLI, the first three lines are `gh release download -R KEBABSELLER6/rwe -p $f -p SHA256SUMS`
followed by the same checksum line. For the server, use `rwe-server-linux-<arch>` the same way.

With Homebrew (macOS or Linux): `brew install kebabseller6/rwe/rwe`.

With Go installed, `go install github.com/KEBABSELLER6/rwe/cmd/rwe@latest` builds the client into
`$(go env GOPATH)/bin` instead (`~/go/bin` by default). To build from a clone: `make build`.

`~/.local/bin` must be on your `PATH`; macOS doesn't add it by default. If `rwe version` still shows
the old version, either an older `rwe` comes first on `PATH` (`which -a rwe` lists them all) or your
shell remembers where it found `rwe` before (`hash -r`, or open a new shell). After upgrading,
restart your agent's MCP server so it picks up the new binary.

## What it is not

- **Not an agent sandbox or microVM platform.** rwe doesn't run agents. The agent stays on your
  machine; rwe only runs the commands it asks for.
- **Not a CI system.** No pipelines, triggers, caching or history. It's a fast "does this pass?" loop.
- **Not a security boundary.** Containers run as the server's user with `no-new-privileges` and a
  pids limit, and they _have network access_ unless the job asks for none (`rwe run --network none`,
  or `network: "none"` in the MCP `run` tool). Treat a job as code running on the box.
- **Simple auth.** A shared token (`RWE_TOKEN`) and/or OAuth2 device-code login against an OIDC
  provider, with one required group; no per-user permissions. Without either, anyone who can reach the
  port can run containers on the box. Over plain `http://` tokens are sent in the clear, so keep rwe on
  a private network you control (LAN, Tailscale, …) or behind TLS.
- **Docker or rootless Podman.** Jobs get no engine of their own; a server can opt in to sharing its
  engine socket with every job ([Sharing the engine socket](#sharing-the-engine-socket-with-jobs)).

## Current state

Works today:

- Workspace create and diff sync, deletions, hash-pinned jobs
- Docker or rootless Podman runner with timeout, memory and CPU limits, live log streaming
- `rwe run` CLI with the job's exit code (124 timeout, 125 infrastructure error)
- `rwe mcp` with `run`, `logs` and `stats` tools
- Run history in `.rwe/runs.jsonl`, shown by `rwe stats` and the MCP `stats` tool
- User and project config files, env overrides
- Auth: shared token and/or OAuth2 device-code login (`rwe login`, OIDC issuer + required group)
- Cache directories kept between jobs (`caches` in `.rwe.json`); see [BENCHMARKS.md](BENCHMARKS.md)
- Opt-in engine socket for jobs (e.g. Testcontainers): `RWE_ENGINE_SOCKET` on the server
- No network for a job on request: `rwe run --network none` or the MCP `run` tool's `network` argument
- Artifacts: files a job leaves behind, downloaded to `.rwe/artifacts/<job>/` (`artifacts` in `.rwe.json`, `rwe run -a`, or the MCP `run` tool); see [examples/](examples/#artifacts)
- Cleanup on the box: old job logs, workspaces, shared caches and artifacts are deleted after a configurable time, and oversized artifacts are dropped; `0` turns each off. See [examples/](examples/#config-precedence)

Known limits:

- A server restart ends running jobs with status `error` and removes their containers. Queued jobs are queued again, unless their workspace changed or is gone.
- A sync with a running job gets 409: one job per workspace at a time.
- Only the exec bit of a file is synced, not its full mode (files are 0644 or 0755).
- Symlinks are not synced; `rwe run` and the MCP `run` tool warn about the ones they skip.
- Artifacts: only regular files and directories come back, no symlinks. Globs are one level deep (`*`, `?`, `[a-z]`), no `**`. Locally only the latest job's artifacts are kept.
- Caches have no size cap.

## Running the server

On a Linux box with Docker and systemd, using the files in [`deploy/`](deploy/):

```sh
sudo useradd --system --groups docker --home-dir /var/lib/rwe --no-create-home --shell /usr/sbin/nologin rwe
sudo install -m 755 rwe-server-linux-amd64 /usr/local/bin/rwe-server   # checked as in Install
sudo install -D -m 600 deploy/server.env /etc/rwe/server.env   # then set RWE_TOKEN, e.g. openssl rand -hex 32
sudo install -m 644 deploy/rwe.service /etc/systemd/system/rwe.service
sudo systemctl daemon-reload
sudo systemctl enable --now rwe
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8999/jobs/healthcheck   # 400, or 401 with a token: rwe answers
```

- `rwe` is a system user; jobs run as its uid. It needs the `docker` group, which is root-equivalent
  on the box; see [What it is not](#what-it-is-not). systemd creates `/var/lib/rwe` (`RWE_DATA`) for it.
- Edit `/etc/rwe/server.env` for the address, job memory cap and retention times
  (all settings: [examples/](examples/#config-precedence)), then `sudo systemctl restart rwe`.
- Logs: `journalctl -u rwe -f`. From your machine, `rwe run -i busybox -- true` checks the whole path.
- Upgrade: install the new `rwe-server` over the old one and restart. Queued jobs are queued again;
  running ones end with `error`, so restart between jobs.
- Auth with a shared token: put the same token in `"token"` of `~/.config/rwe/config.json` on your machine
  (or `RWE_TOKEN`); the CLI and `rwe mcp` send it as `Authorization: Bearer`. A `.rwe.json` with `token`,
  `server` or `oidc_*` is an error, since project files get committed. An empty `RWE_TOKEN` turns auth off.
- Auth with OAuth2 device code: set `RWE_OIDC_ISSUER` (exactly as the provider names it, usually with a
  trailing `/`), `RWE_OIDC_CLIENT_ID` and `RWE_OIDC_GROUP` on the server. It reads the issuer's discovery
  document at startup and accepts signed JWT access tokens issued to that client (`aud`) whose userinfo
  `groups` include that group (401 invalid or another app's token, 403 missing group). It remembers each
  token's group answer for a minute, so removing a user from the group takes up to a minute to apply.
  On your machine add `"oidc_issuer"` and `"oidc_client_id"` (a public client with the device code
  grant) to `~/.config/rwe/config.json`, then `rwe login`: it shows a URL and a code to confirm in the
  browser, and stores the token in the OS keyring, or in `~/.config/rwe/token.json` (mode 600) without
  one. `rwe run` and `rwe mcp` refresh it on their own; `rwe logout` forgets it. A static token, when
  set, wins over the login, so CI and headless machines can keep using `RWE_TOKEN`.
- Private images: log in once as `rwe`, with `DOCKER_CONFIG` pointing inside its data dir
  (the unit hides home dirs). Use a read-only token, e.g. `read:packages` for ghcr.io:
  ```sh
  sudo -u rwe mkdir -m 700 /var/lib/rwe/docker
  sudo -u rwe env DOCKER_CONFIG=/var/lib/rwe/docker docker login ghcr.io -u <user>
  ```
  Then uncomment `DOCKER_CONFIG` in `/etc/rwe/server.env` and restart. Credentials stay on the box;
  jobs don't mount that directory.
- Even with a token, only your network should reach rwe. Either firewall the port
  (`sudo ufw allow from 192.168.1.0/24 to any port 8999`) or bind `RWE_ADDR` to an address only a
  reverse proxy reaches and let the proxy add TLS and an IP allowlist. [`deploy/traefik.yml`](deploy/traefik.yml)
  is a Traefik file-provider route for that, with rwe on the Docker bridge gateway (`172.18.0.1:8999`)
  and a Tailscale allowlist. Log streaming is plain SSE and passes through as is. The client then
  uses `{"server": "https://rwe.example.com"}`.

### With rootless Podman

Jobs run under the `rwe` user's own Podman, so `rwe` needs no `docker` group and nothing on the box
runs as root for it. Set up the user, then add the systemd drop-in [`deploy/podman.conf`](deploy/podman.conf):

```sh
sudo useradd --system --home-dir /var/lib/rwe --no-create-home --shell /usr/sbin/nologin rwe   # no docker group
grep . /etc/subuid   # pick a 65536-id range after the last one
sudo usermod --add-subuids 231072-296607 --add-subgids 231072-296607 rwe
sudo loginctl enable-linger rwe   # keeps /run/user/$(id -u rwe) and rwe's cgroup across reboots
sudo install -D -m 644 deploy/podman.conf /etc/systemd/system/rwe.service.d/podman.conf   # replace 999 with $(id -u rwe)
```

Set `RWE_ENGINE=podman` in `/etc/rwe/server.env`, then `sudo systemctl daemon-reload && sudo systemctl restart rwe`.

- The drop-in turns off `NoNewPrivileges` for the server (Podman needs the setuid `newuidmap` to set up
  rwe's user namespace) and hides home dirs except `/run/user/<uid>`. Jobs still get `no-new-privileges`.
- Jobs run as root (`--user 0:0`, even when the image sets a `USER`); on the box that is the unprivileged
  `rwe` user, and files land owned by `rwe`.
  Tools that refuse root (e.g. `initdb`) don't run, npm and pip print warnings.
- A missing command exits 1 under Podman (its init logs `failed to exec pid1`), not 127 as under Docker.
- Use full image names (`docker.io/library/node:26`): Podman resolves short names only through its alias list.
- Images live in `/var/lib/rwe/.local/share/containers`, next to rwe's data.
- Private images: Podman ignores `DOCKER_CONFIG`, and its default login file under `/run/user` is gone
  after a reboot. Log in to a file in the data dir and point `REGISTRY_AUTH_FILE` in
  `/etc/rwe/server.env` at it:
  `cd /tmp && sudo -H -u rwe XDG_RUNTIME_DIR=/run/user/$(id -u rwe) podman login --authfile /var/lib/rwe/containers/auth.json ghcr.io -u <user>`.
- Run Podman by hand as `rwe` from a directory it can read:
  `cd /tmp && sudo -H -u rwe XDG_RUNTIME_DIR=/run/user/$(id -u rwe) podman images`.

### Sharing the engine socket with jobs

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
- Containers a job starts are siblings, not children: rwe doesn't label them, and neither its startup
  cleanup nor a job timeout removes them. Testcontainers removes its own (Ryuk); for anything else,
  clean up in the job.
- Jobs reach sibling containers over the engine's network, so not with `--network none`.

## Development

```sh
make test    # go test -race ./...; e2e/ and Docker runner tests skip without Docker
make vet
goreleaser release --snapshot --clean   # release assets + SHA256SUMS in dist/
```
