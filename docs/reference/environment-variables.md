# Environment variables

## SwarmCD

| Variable | Default | Description |
|---|---|---|
| `CONFIGS_PATH` | `.` (the working directory, `/app` in the image) | Directory SwarmCD reads `config.yaml`, `repos.yaml` and `stacks.yaml` from. Doesn't affect relative paths inside those files. |
| `LOG_LEVEL` | `info` | Log level: `debug`, `info`, `warn` or `error`, in any case. Any other value means `info`. Logs are written to standard error. |

## Docker

SwarmCD uses the Docker CLI library to talk to Docker.

| Variable | Default | Description |
|---|---|---|
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Address of the Docker API to deploy stacks with. Must be a Swarm manager. |
| `DOCKER_CONFIG` | `~/.docker` (`/root/.docker` in the image) | Directory containing `config.json`, which holds registry credentials. |

## SOPS

The sops library embedded in SwarmCD reads its usual environment variables. The
ones below are the most common.

| Variable | Description |
|---|---|
| `SOPS_AGE_KEY_FILE` | Path of the age key file used to decrypt sops files. |
| `SOPS_AGE_KEY` | age key used to decrypt sops files. |

## Docker image

These variables are read by the image's entrypoint or set by the image.

| Variable | Default | Description |
|---|---|---|
| `SOPS_GPG_PRIVATE_KEY_FILE` | none | Path of a GPG private key file. The entrypoint imports it into the GPG keyring before starting SwarmCD. Takes precedence over `SOPS_GPG_PRIVATE_KEY`. |
| `SOPS_GPG_PRIVATE_KEY` | none | GPG private key, imported by the entrypoint like `SOPS_GPG_PRIVATE_KEY_FILE`. |
| `GIN_MODE` | `release` | Mode of the Gin web framework. Set by the image. |

If the entrypoint can't import a GPG key, the container exits with status 1.
