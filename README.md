# footfall-backend

## Getting started

### Supported

- Windows 11 with Docker Desktop
- Ubuntu on WSL2 with Docker Desktop's WSL integration, cloned inside the distro
- Ubuntu with Docker Engine

Other Linux distributions, and WSL2 with its own Docker Engine, should work like Ubuntu but haven't been tried; see [Linux and WSL](#linux-and-wsl).

### Not supported

- ARM machines, such as Apple Silicon Macs and Windows on ARM: the camera SDK is built for x86-64 only
- Intel Macs: no one has tried one
- A Windows checkout used from WSL through `/mnt/c`: WSL can't read the files `make setup` writes there

### Prerequisites

- Git and GNU Make
- Docker Desktop, or Docker Engine on Linux, with Compose 2.20 or later and buildx
- Read access to the camera SDK image, `ghcr.io/alermi/rssdk` (see [Camera SDK](#camera-sdk))
- A Clerk development instance with Organizations turned on, and an organization in it for system admins (see [System admins](#system-admins)). Up to two more are optional, one for each dev tenant: a tenant without one is seeded unlinked, so only system admins can reach it

### Steps

1. Run `docker login ghcr.io` with a token that can read the SDK image (see [Camera SDK](#camera-sdk)). `make setup` works without it, but `make dev` needs it.
2. Copy the env template: `cp .env.example .env` works in PowerShell, Git Bash and on Linux. In cmd, use `copy .env.example .env`.
3. Fill in the Clerk values in `.env`. Its comments say where each one comes from.
4. Run `make setup`. It starts the dev Infisical, sets it up and writes the app's identity to `.env.generated.infisical-client`. It leaves the dev infra running, and running it again changes nothing.
5. Run `make dev`.

### Linux and WSL

On Linux, install Docker Engine by [Docker's instructions](https://docs.docker.com/engine/install/), which include the Compose and buildx plugins. This repo needs Compose 2.20 or later, for `include:`, and a distro's own packages can be older.

On Windows without Docker Desktop, do the same inside a WSL2 distro, and clone and run everything there. Docker's native engine for Windows runs only Windows containers, so it can't run this repo's Linux images.

### Env files

| File | Holds | Written by | Read by |
|---|---|---|---|
| `.env.example` | The name of every variable `.env` needs, with blank values. Committed. | Whoever adds a variable | You, to make `.env` |
| `.env` | Your Clerk values and the optional settings. | You | `make setup`, `make dev`, `make prod-sim` and the tests |
| `.env.generated.infisical-server` | The local Infisical's keys and admin login. | `make setup` or a `test*` target, if it's missing | The dev and test Infisicals, `make setup` and the tests' bootstrap |
| `.env.generated.infisical-client` | The app's client ID and secret in the dev Infisical, and its project ID. | `make setup` | `make dev`, `make prod-sim` |

All but `.env.example` are untracked, and the generated files are never edited by hand.

### System admins

Clerk's roles apply only inside one organization, so Clerk has no app-wide admin of its own. Instead of a flag on each user, this app reserves one organization as its admin group, the one whose ID is in `SYSTEM_ADMIN_ORG_ID`. Anyone in it, in any role, can create tenants, send the invites that set up a tenant's organization, and reach every tenant. Everyone else reaches only the tenants whose organizations they belong to.

### Dev Infisical

To use its UI, open http://localhost:8080 and log in as `admin@example.com` with the `INFISICAL_BOOTSTRAP_PASSWORD` from `.env.generated.infisical-server`. The first time, open All Projects and choose Join as Admin on `dev-project`. `make setup` creates the project through the bootstrap's admin identity, so your user isn't a member yet. The app keeps one folder per tenant in the project's Development environment.

To start it over, run `docker compose -f compose-infra.yaml down -v --remove-orphans`, then `make setup`. That stops the dev infra whichever target started it and deletes both dev databases, which costs nothing: dev rebuilds its own data on every start. The generated files stay. `make setup` sets up the fresh Infisical with the keys already in `.env.generated.infisical-server`, and replaces `.env.generated.infisical-client`, whose identity was in the deleted data.

Start over the same way when the keys no longer match the data. That happens after deleting `.env.generated.infisical-server`: `make setup` then writes new keys, which can't read data written with the old ones. Then `make setup` and `make dev` stop with `dependency failed to start: container ...-infisical-1 is unhealthy`, and Infisical's log says `Unsupported state or unable to authenticate data`.

## Where each file runs

Only `compose-prod.yaml` runs in production: Coolify deploys it to a Linux VPS. The other compose files are local tooling for developer machines, meaning the setups listed under [Supported](#supported). CI on Ubuntu (GitHub Actions) also runs the ones the table marks.

| File | Purpose | Runs on | Started by |
|---|---|---|---|
| `compose-prod.yaml` | The app (`footfall-backend`) and its migration gate (`db-migrate`). Coolify supplies every variable it lists. | Linux VPS, via Coolify. Also developer machines and CI, for prod-sim. | Coolify, `make prod-sim` |
| `compose-infra.yaml` | Local Postgres, Infisical, Redis and Infisical's Postgres, published on localhost only. Data is kept in the named volumes `postgres-data` and `postgres-infisical-data`, which `down` keeps and `down -v` deletes. Also `setup-infisical-client`, which sets up that Infisical and only `make setup` runs. | Developer machines. Also CI. | `make setup`, `make dev`, `make prod-sim` |
| `compose-dev.yaml` | The app with hot reload (air). Includes `compose-infra.yaml`. | Developer machines | `make dev` |
| `compose-it.yaml` | Integration tests against throwaway Postgres and Infisical, published on localhost only. | Developer machines. Also CI. | `make test` and the other `test*` targets |
| `compose-setup.yaml` | Writes `.env.generated.infisical-server`, the local Infisical's keys and admin login, if it's missing. | Developer machines. Also CI. | `make setup` and the `test*` targets |
| `compose.debug.yaml` | Delve overlay for `compose-it.yaml`. | Developer machines | `make debug-test` |
| `prod-sim.env` | Local addresses and settings for the variables `compose-prod.yaml` requires. The addresses are the infra's service names, since prod-sim runs in the infra's Compose project. | Developer machines. Also CI. | `make prod-sim` |

The passwords in the local files are throwaway credentials for containers that only exist on a developer machine or a CI runner. Real secrets live in `.env`, which is untracked, and in Coolify for production. The local Infisical's keys and logins are generated into untracked files instead; [Env files](#env-files) lists them.

## Camera SDK

The RaySharp camera SDK is proprietary, so its libraries and headers aren't in this repo. The Dockerfile's `rssdk` stage copies them from the private image `ghcr.io/alermi/rssdk`.

- With access to that image, run `docker login ghcr.io` once with a classic token that has `read:packages`. Every target then builds as usual.
- Without access, bring your own copy of the SDK and replace the stage with it:

  ```sh
  docker build --build-context rssdk=path/to/sdk --target runtime .
  ```

  The folder needs the same layout as the image:

  ```
  RSMedia.h
  RSParameter.h
  RSSDKWrapper.h
  bin/    the SDK's .so files, libjson-c.so.5.1.0, and OpenSSL 1.1's libssl.so.1.1 and libcrypto.so.1.1
  ```

  The SDK needs OpenSSL 1.1, which Debian bookworm no longer ships. The `make` targets don't pass `--build-context`, so they always use the image.

## Production rehearsal

`make prod-sim` runs `compose-prod.yaml`, the file Coolify deploys, unchanged against the local infra, in the same Compose project. `make prod-sim-up` starts it without following the logs, and `make prod-sim-down` stops it.

- Dev and prod-sim run one at a time: starting either replaces the other's app.
- `make test` and starting over also remove prod-sim, along with the infra it runs on.
- Variables set in your shell override the env files, as usual for Compose. Don't set the app's variables globally.
