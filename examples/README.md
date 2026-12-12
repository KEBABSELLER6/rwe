# Using rwe from a project

This repo verifies itself with rwe: its own [`.rwe.json`](../.rwe.json) picks the image, and
`rwe run -- make test` from the repo root runs the test suite on the server.
The files here are the parts that differ per machine or per project.

| File | Copy to | Purpose |
|---|---|---|
| [`config.json`](config.json) | `~/.config/rwe/config.json` | Which server to talk to |
| [`.mcp.json`](.mcp.json) | `<project>/.mcp.json` | Registers `rwe mcp` with Claude Code for that project |
| [`AGENTS.md`](AGENTS.md) | paste into `<project>/CLAUDE.md` or `AGENTS.md` | Tells the agent to verify remotely instead of locally |

Per project you also want a `.rwe.json`, like the one at this repo's root:

```json
{ "image": "golang:1.27", "caches": ["/tmp/.cache/go-build"] }
```

See [Caches](#caches) for ready-made ones per stack.

## Setup

1. Start the server on the box (needs Docker), see [Running the server](../README.md#running-the-server).
2. Install the client on your machine from a release, see [Install the CLI](../README.md#install-the-cli).
3. Write `~/.config/rwe/config.json` with the server address.
4. Check it by verifying this repo: `rwe run -- make test` (exit code is the job's).
5. In the project you want to verify, add `.rwe.json`, `.mcp.json` and the `AGENTS.md` snippet.
   Instead of `.mcp.json` you can register it for yourself only: `claude mcp add rwe -- rwe mcp`.

## Config precedence

Later wins: built-in defaults (`http://localhost:8999`, `golang:1.27`) →
`~/.config/rwe/config.json` → `<project>/.rwe.json` → `RWE_URL` / `RWE_IMAGE` → `rwe run -i IMAGE`.
Both files accept `image`, `caches` and `artifacts`; unknown keys are an error.
`server`, `token`, `oidc_issuer` and `oidc_client_id` are accepted only in `~/.config/rwe/config.json`
(or `RWE_URL` / `RWE_TOKEN`), so a cloned repo can't send your credentials to its own server; see
[Auth](../README.md#auth).

The server has no config file: `-addr` / `-data` flags, defaulting to `RWE_ADDR` / `RWE_DATA`,
then `:8999` / `local_data`. `RWE_ENGINE` (or `-engine`) is `docker` (default) or `podman`. `RWE_TOKEN` (or `-token`) makes every request need
`Authorization: Bearer <token>`; unset means no auth. `RWE_OIDC_ISSUER`, `RWE_OIDC_CLIENT_ID` and `RWE_OIDC_GROUP` (or
`-oidc-issuer` / `-oidc-client-id` / `-oidc-group`) also accept OAuth2 access tokens that issuer gave
to that client, for users in that group.
`RWE_ENGINE_SOCKET` (or `-engine-socket`) mounts that engine socket into every job; unset means jobs
get none. See [Sharing the engine socket](../README.md#sharing-the-engine-socket-with-jobs).
`RWE_JOB_MEMORY` (or `-job-memory`, e.g. `2g`) caps each job's memory:
it is the default for jobs that set none, and a job asking for more is rejected. Unset means no cap.
`RWE_LOG_RETENTION` (or `-log-retention`, default `168h`) deletes a job's log that long after it
finished; its status stays available. `0` keeps logs forever.
`RWE_WORKSPACE_RETENTION` (or `-workspace-retention`, default `720h`) deletes a workspace that long
after its last sync or job; the next `rwe run` uploads a fresh one. `0` keeps workspaces forever.
`RWE_CACHE_RETENTION` (or `-cache-retention`, default `720h`) deletes a shared cache that long after
the last job that used it; `0` keeps them forever. A workspace's own caches are deleted together with
the workspace. `RWE_MAX_CACHES` (or `-max-caches`, default `8`) is the most caches one job may list.
`RWE_ARTIFACT_RETENTION` (or `-artifact-retention`, default `24h`) deletes a job's artifacts that long
after it finished. `RWE_ARTIFACT_MAX_SIZE` (or `-artifact-max-size`, default `256m`) drops a job's
artifacts when together they are larger; the job's status is unaffected. `0` turns either off.
Under systemd, [`deploy/rwe.service`](../deploy/rwe.service) loads them from `/etc/rwe/server.env`
([`deploy/server.env`](../deploy/server.env)); `systemctl restart rwe` picks up changes.

## Caches

`caches` lists container paths that are kept between jobs, so installs and builds start warm.
Jobs run as the server's user with `HOME=/tmp`, so tool caches usually live under `/tmp`.

- A path under `/workspace` is kept per workspace, e.g. `/workspace/node_modules`.
- Any other path is shared by every job on the server, which suits download and build caches.
- With `RWE_WORKERS` above 1, jobs from different workspaces can write a shared cache at the same
  time. Go, npm, pnpm, uv and Cargo caches are made for that. For a cache without its own locking
  (e.g. Maven's `/tmp/.m2`), point the tool at a path under `/workspace` and cache that (Maven:
  `-Dmaven.repo.local=/workspace/.m2`), or keep `RWE_WORKERS` at 1.
- Docker creates missing parent directories of a cache path as root, and the job can't write
  there. If a tool also writes next to its cache, cache the parent instead (Go: `/go/pkg`, not
  `/go/pkg/mod`).
- They live in `<data>/caches` on the box; delete that directory to start cold again. Unused caches
  are deleted on their own, see `RWE_CACHE_RETENTION` above.

Tested setups, with timings in [BENCHMARKS.md](../BENCHMARKS.md):

| Stack | Example |
|---|---|
| Go | [`go/`](go/) |
| Python (uv) | [`python/`](python/) |
| Node (npm) | [`node/`](node/) |
| Node (pnpm) | [`pnpm/`](pnpm/) |
| Bun | [`bun/`](bun/) |
| Rust | [`rust/`](rust/) |

## Artifacts

`artifacts` lists files or directories, relative to the project root, that come back after a job:

```json
{ "image": "golang:1.27", "artifacts": ["coverage.out", "dist"] }
```

- Entries may be globs, matched after the job: `*`, `?` and `[a-z]` within one path segment, e.g.
  `reports/*/junit.xml`. There is no `**`. A match inside another match comes back once, with its parent.
- They are collected whatever the job's status, so a failed run's test reports come back too.
- `rwe run -a PATH` (repeatable) and the MCP `run` tool's `artifacts` argument replace the list for one job.
- They land in `.rwe/artifacts/<job id>/`, keeping their paths. Each download replaces the previous
  job's, so only the latest are kept.
- A path or glob that matches nothing is noted in the job log, not an error. Paths inside a workspace
  cache (e.g. `node_modules`) don't come back.
