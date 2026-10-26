# go-listen

## Getting started

This works on Windows with Docker Desktop. Linux, WSL and Apple Silicon aren't supported yet, and Intel macOS is untested.

1. Get access to the camera SDK image and run `docker login ghcr.io` (see [Camera SDK](#camera-sdk)). `make setup` works without it, but `make dev` needs it.
2. Copy the env template: `cp .env.example .env` works in PowerShell, Git Bash, macOS and Linux. In cmd, use `copy .env.example .env`.
3. Fill in the Clerk values in `.env`. Its comments say where each one comes from.
4. Run `make setup`. It starts the dev Infisical, sets it up and writes the app's identity to `.env.generated.infisical-client`. It leaves the dev infra running, and running it again changes nothing.
5. Run `make dev`.

### Env files

| File | Holds | Written by | Read by |
|---|---|---|---|
| `.env.example` | The name of every variable `.env` needs, with blank values. Committed. | Whoever adds a variable | You, to make `.env` |
| `.env` | Your Clerk values and the optional settings. | You | `make setup`, `make dev`, `make prod-sim` and the tests |
| `.env.generated.infisical-server` | The local Infisical's keys and admin login. | `make setup` or a `test*` target, if it's missing | The dev and test Infisicals, `make setup` and the tests' bootstrap |
| `.env.generated.infisical-client` | The app's client ID and secret in the dev Infisical, and its project ID. | `make setup` | `make dev`, `make prod-sim` |

All but `.env.example` are untracked, and the generated files are never edited by hand.

### Dev Infisical

To use its UI, open http://localhost:8080 and log in as `admin@example.com` with the `INFISICAL_BOOTSTRAP_PASSWORD` from `.env.generated.infisical-server`. The first time, open All Projects and choose Join as Admin on `dev-project`. `make setup` creates the project through the bootstrap's admin identity, so your user isn't a member yet. The app keeps one folder per tenant in the project's Development environment.

To start it over, run `make dev-down`, delete `postgres-infisical-data/`, then run `make setup`. `make dev-down` stops the dev infra whichever target started it.

Start over the same way when the keys no longer match the data, because only the keys in `.env.generated.infisical-server` can read it. That happens after deleting that file, and on a checkout whose dev data predates `make setup`. Then `make setup` and `make dev` stop with `dependency failed to start: container ...-alte-infisical-1 is unhealthy`, and Infisical's log says `Unsupported state or unable to authenticate data`.

## Where each file runs

Only `compose-prod.yaml` runs in production: Coolify deploys it to a Linux VPS. The other compose files are local tooling for Windows with Docker Desktop. The exceptions are the test stack and `compose-setup.yaml`, which CI also runs on Linux.

| File | Purpose | Runs on | Started by |
|---|---|---|---|
| `compose-prod.yaml` | The app (`alte-listen`) and its migration gate (`db-migrate`). Coolify supplies every variable it lists. | Linux VPS, via Coolify. Also locally, for prod-sim. | Coolify, `make prod-sim` |
| `compose-infra.yaml` | Local Postgres, Infisical, Redis and Infisical's Postgres. Data is kept in `postgres-data/` and `postgres-infisical-data/`. Also `alte-setup-infisical-client`, which sets up that Infisical and only `make setup` runs. | Windows, Docker Desktop | `make setup`, `make dev`, `make prod-sim` |
| `compose-dev.yaml` | The app with hot reload (air). Includes `compose-infra.yaml`. | Windows, Docker Desktop | `make dev` |
| `compose-it.yaml` | Integration tests against throwaway Postgres and Infisical. | Windows, Docker Desktop. Also CI on Ubuntu (GitHub Actions). | `make test` and the other `test*` targets |
| `compose-setup.yaml` | Writes `.env.generated.infisical-server`, the local Infisical's keys and admin login, if it's missing. | Windows, Docker Desktop. Also CI on Ubuntu (GitHub Actions). | `make setup` and the `test*` targets |
| `compose.debug.yaml` | Delve overlay for `compose-it.yaml`. | Windows, Docker Desktop | `make debug-test` |
| `prod-sim.env` | Local addresses and settings for the variables `compose-prod.yaml` requires. The addresses reach the infra through `host.docker.internal`. | Windows, Docker Desktop | `make prod-sim` |

The `Makefile` runs on Windows (GNU Make, from PowerShell or Git Bash) and in CI on Linux, so its recipes can't rely on POSIX-only tools.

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

  The SDK needs OpenSSL 1.1, which Debian bookworm no longer ships. The `make` targets don't pass `--build-context`, so they always use the image. The exceptions are `make setup` and `make .env.generated.infisical-server`, whose `setup` stage doesn't need the SDK.
- To publish a new SDK version, put its files in `external/rssdkadapter/` (Git ignores them there, and so do builds from the repo root), build the image with `docker build -f external/rssdkadapter/sdk.Dockerfile -t ghcr.io/alermi/rssdk:<next> external/rssdkadapter`, push it, and update the tag in the Dockerfile.

## Production rehearsal

`make prod-sim` starts `compose-infra.yaml`, then runs `compose-prod.yaml` unchanged as its own project, `go-listen-prod-sim`, with values from `.env`, `.env.generated.infisical-client` and `prod-sim.env`. The app reaches the infra through its published ports via `host.docker.internal`, which Docker Desktop provides. `make prod-sim-down` stops both.

- Dev and prod-sim both publish port 3001, so run one at a time. Stop dev with `make dev-down`.
- Variables set in your shell override these env files, as usual for Compose. Don't set the app's variables globally.
