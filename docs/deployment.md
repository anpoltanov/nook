# Deploying nook

One container. GitHub Actions builds `ghcr.io/anpoltanov/nook` and Portainer runs this repository as a Git stack. The compose file is `docker-compose.yml` at the root.

## Image

A push to `main` publishes two tags:

- `latest`
- `sha-<full commit>`

A version tag such as `v0.1.0` publishes that tag and does not move `latest`. The image is built for `linux/amd64` and `linux/arm64`.

The repository is private, so the package is private too. Portainer cannot pull it until the host has credentials for `ghcr.io`.

### Pull credentials

1. Create a GitHub personal access token that can read packages. A classic token needs `read:packages`. A fine-grained token needs Packages: read on this repository.
2. In Portainer, open Registries and add `ghcr.io`. The username is the GitHub login. The password is the token.
3. Leave the package private. Changing visibility is a package setting on GitHub, not something the workflow does.

### What GitHub Actions needs

The release workflow grants `packages: write` so `GITHUB_TOKEN` can push the image. It also grants `id-token: write` and `attestations: write` for the build attestation. That attestation stays on GitHub and is not pushed to GHCR, same as `sane_php_frontend`, so the registry does not fill up with untagged versions.

No secret is required to build or push. If the repository Actions policy is "Read repository contents and packages permissions", the push is rejected. Under Settings → Actions → General → Workflow permissions, allow read and write for `GITHUB_TOKEN`.

## Portainer stack

1. Stacks → Add stack → Repository.
2. Repository URL: the git URL Portainer can clone. A private repository needs Git credentials on the Portainer side.
3. Compose path: `docker-compose.yml`. Reference: `main`.
4. Environment variables, also listed in `.env.example`:

| Variable | Required | Meaning |
| --- | --- | --- |
| `NOOK_BASE_URL` | yes | Public https origin, for example `https://nook.example`. No path. |
| `NOOK_PORT` | no | Host port published on the LAN. Default `8080`. The process inside the container always listens on `8080`. |
| `NOOK_TAG` | no | Image tag. Default `latest`. |
| `TZ` | no | Container time zone. Default `Europe/Moscow`. |
| `NOOK_LOG_LEVEL` | no | `debug`, `info`, `warn`, or `error`. Default `info`. |

5. Select the `ghcr.io` registry so the stack can pull the private image.
6. Deploy.

The named volume `nook_data` is mounted at `/data`. The database file will be `/data/kanban.db`. The process runs as uid `65532`. A volume Portainer creates for the first time inherits that ownership from the image. A bind mount has to be writable by uid `65532`.

The compose file caps the container at one CPU and reserves 32 MB. It does not set a memory limit: a Wekan import can spike, and the idle process is small.

### Webhook

After a successful push to `main`, Actions POSTs the Portainer stack webhook so the stack pulls `latest` and recreates the container. Version tags do not call the webhook, because they do not move `latest`.

1. In Portainer, open the stack, then Webhooks, and create one. Copy the URL.
2. In GitHub, open the repository → Settings → Secrets and variables → Actions → New repository secret.
3. Name: `PORTAINER_WEBHOOK_URL`. Value: that URL.

If the secret is empty, the image is still pushed and the workflow succeeds.

## In front of the container

TLS stays on the Apache host that already fronts the other apps. Proxy to the container's LAN port. Do not publish that port on the internet. The container speaks HTTP. `NOOK_BASE_URL` is the https origin people and phones use.

## Check

`GET /healthz` returns `{"status":"ok"}` when the process can reach the database. The image healthcheck runs `/app/nook healthcheck` and does not need curl in the image.
