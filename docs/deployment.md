# Deploying nook

One container. GitHub Actions builds `ghcr.io/anpoltanov/nook`. Portainer runs this repository as a Git stack. The compose file is `docker-compose.yml` at the root.

## Image

A push to `main` publishes `latest` and `sha-<full commit>`. A version tag such as `v0.1.0` publishes that tag and does not move `latest`. The image is `linux/amd64` and `linux/arm64`.

The repository is public. In the package settings for `ghcr.io/anpoltanov/nook`, set the visibility to public. Portainer can then pull the image with no registry login.

If the package is left private, Portainer needs a `ghcr.io` registry: a GitHub username and a personal access token with `read:packages`. A private fork of this repository needs Git credentials in Portainer as well.

The release workflow uses `GITHUB_TOKEN` with `packages: write` to push the image. The build attestation stays on GitHub and is not pushed to the registry.

## Portainer stack

1. Stacks → Add stack → Repository.
2. Repository URL: `https://github.com/anpoltanov/nook`. Compose path: `docker-compose.yml`. Reference: `main`.
3. Environment variables, also listed in `.env.example`:

| Variable | Required | Meaning |
| --- | --- | --- |
| `NOOK_BASE_URL` | yes | Public https origin, for example `https://nook.example.com`. No path. |
| `NOOK_PORT` | no | Host port on the LAN. Default `8080`. The process inside the container listens on `8080`. |
| `NOOK_TAG` | no | Image tag. Default `latest`. |
| `NOOK_DEFAULT_LOCALE` | no | Language for a new user. `en` or `ru`. Default `en`. |
| `NOOK_DEFAULT_TIMEZONE` | no | Time zone for a new user. Default `UTC`. |
| `TZ` | no | Container clock. Default `UTC`. |
| `NOOK_LOG_LEVEL` | no | `debug`, `info`, `warn`, or `error`. Default `info`. |
| `NOOK_BOOTSTRAP_USERNAME` | no | First admin, used only when the database has no users. |
| `NOOK_BOOTSTRAP_PASSWORD` | no | Password for that account. Required when the username is set. |
| `NOOK_BOOTSTRAP_DISPLAY_NAME` | no | Display name. Defaults to the username. |
| `NOOK_COOKIE_SECURE` | no | `true` or `false`. Default follows `NOOK_BASE_URL`: on for https. |

4. Deploy. Do not publish `NOOK_PORT` on the internet. Apache on the same host terminates TLS.

The named volume `nook_data` is mounted at `/data`. The database file will be `/data/kanban.db`. The process runs as uid `65532`. A new named volume inherits that ownership from the image. A bind mount has to be writable by uid `65532`.

The compose file caps the container at one CPU and reserves 32 MB. It does not set a memory limit, so a large import is not killed for memory.

GitHub Actions publishes the image to `ghcr.io`. Portainer deploys `docker-compose.yml` from this repository.

## Apache

TLS stays on Apache. The example vhost is `deploy/apache/nook.conf`.

```bash
sudo a2enmod ssl headers proxy proxy_http proxy_wstunnel rewrite
```

`NOOK_BASE_URL` is the public origin of that vhost (`https://nook.example.com` in the example). Set `Define NOOK_PORT` in the vhost to the same host port as the compose file. The certificate paths are Let's Encrypt placeholders.

Realtime is Server-Sent Events at `/api/v1/boards/<id>/events`. The vhost turns off buffering and connection reuse on that path and gives it a one-hour timeout. The app does not speak WebSocket. The vhost still allows an `Upgrade: websocket` pass-through for a later swap. The process does not read `X-Forwarded-*` and has no trusted-proxy setting. Apache sets `X-Forwarded-Proto` and `X-Forwarded-For` for when the app starts using them.

`LimitRequestBody` is 26214400 bytes (25 MiB), the attachment cap.

## Check

`GET /healthz` returns `{"status":"ok"}` when the process can reach the database. The image healthcheck runs `/app/nook healthcheck`.

The first admin can also be created with `docker exec -e NOOK_PASSWORD=… <container> /app/nook user add andrey --admin`. Login rate limits use the TCP peer. Behind Apache that peer is the proxy, and a separate per-username limit still applies.
