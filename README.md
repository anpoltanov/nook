# Nook

Nook is a personal, multi-user, self-hosted kanban: light enough for one household, with access for people and for models on Open WebUI, Web Push notifications, and a Wekan import. The planned stack is Go, SQLite, and a Preact PWA, shipped as a single Docker image built by GitHub Actions and published to ghcr.io, then deployed in Portainer.

**Status:** accounts, and the board, column, and card API. The page is still a placeholder. Requirements are approved.

## Docs

- [Requirements](docs/requirements.md)
- [Deploy](docs/deployment.md) — GHCR, Portainer Git stack, Apache
- [Name](docs/title-options.md) — nook, and the names that were considered
- [Design](docs/design/README.md) — Linen, the baseline. Open [the board](docs/design/design-a-linen.html) in a browser.

## Run

Go 1.27. Configuration is environment variables. `NOOK_PORT` defaults to `8080`, `NOOK_DATA_DIR` to `/data`. The UI default is English (`NOOK_DEFAULT_LOCALE`) and `UTC` (`NOOK_DEFAULT_TIMEZONE`). Russian is the other language.

```bash
make test
NOOK_DATA_DIR=./data make run
```

`GET /healthz` returns `{"status":"ok"}` when the database is open. `nook healthcheck` is the same check, and it is what the image uses.

## Accounts

There is no public signup. The first admin is created when the database has no users, from any one of these:

```bash
NOOK_DATA_DIR=./data NOOK_PASSWORD='a long secret' go run ./cmd/nook user add andrey --admin
```

`NOOK_BOOTSTRAP_USERNAME` and `NOOK_BOOTSTRAP_PASSWORD` do the same thing on startup. `POST /api/v1/setup` does it from the browser, and only while the user list is empty.

An admin creates later accounts. Passwords are hashed with argon2id. People sign in with a cookie; programs send `Authorization: Bearer` with a token from the profile. Login attempts are rate-limited.
