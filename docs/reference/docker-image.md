# Docker image

## Tags

| Image | Description |
|---|---|
| `ghcr.io/m-adawi/swarm-cd:latest` | Latest release. |
| `ghcr.io/m-adawi/swarm-cd:<version>` | A specific release, without the leading `v`. For example, release `v1.11.0` is tagged `1.11.0`. |

Releases are listed on the [GitHub releases page](https://github.com/m-adawi/swarm-cd/releases).

## Platforms

- `linux/amd64`
- `linux/arm64`

## Base image and packages

- Based on `alpine:3.22.1`.
- Includes `ca-certificates` and `gnupg`.

## File layout

| Path | Content |
|---|---|
| `/app` | Working directory. Default location of the configuration files. |
| `/app/swarm-cd` | SwarmCD binary. |
| `/app/ui` | Built web UI. |
| `/app/repos` | Default checkout directory of the repos (`repos_path`), also holding the deployment history and the session key. Not a volume. |
| `/entrypoint.sh` | Entrypoint. |

## Entrypoint and command

- Entrypoint: `/entrypoint.sh`. It imports the GPG key from
  `SOPS_GPG_PRIVATE_KEY_FILE` or `SOPS_GPG_PRIVATE_KEY`, if set, then runs the
  command. If the import fails, it exits with status 1.
- Command: `/app/swarm-cd`.

## Runtime

| Property | Value |
|---|---|
| User | `root` |
| Port | `8080` (set by `address`; not declared with `EXPOSE`) |
| Environment | `GIN_MODE=release` |
| Docker access | Through `/var/run/docker.sock` by default, or `DOCKER_HOST`. The Docker host must be a Swarm manager. |

See [Environment variables](environment-variables.md) for every variable the
image reads.
