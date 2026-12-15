# Nook

Nook is a personal, multi-user, self-hosted kanban: light enough for one household, with access for people and for models on Open WebUI, Web Push notifications, and a Wekan import. The planned stack is Go, SQLite, and a Preact PWA, shipped as a single Docker image built by GitHub Actions and published to ghcr.io, then deployed in Portainer.

**Status:** server skeleton. The binary serves `/healthz` and a placeholder page. Product features are not built yet. Requirements are approved.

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
