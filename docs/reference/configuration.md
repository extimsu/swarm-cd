# Configuration files

SwarmCD is configured with three YAML files: `config.yaml`, `repos.yaml` and
`stacks.yaml`.

## File lookup

- SwarmCD reads the files from the directory in `CONFIGS_PATH`, or from the
  working directory if it isn't set. In the Docker image, the working directory
  is `/app`.
- The files are read once, at startup.
- `config.yaml` is optional. Missing keys take their default values.
- `repos.yaml` is required, unless `config.yaml` has a `repos` key. In that case
  `repos.yaml` isn't read.
- `stacks.yaml` is required, unless `config.yaml` has a `stacks` key. In that
  case `stacks.yaml` isn't read.
- Besides `.yaml`, the files can have any extension the
  [Viper](https://github.com/spf13/viper) library reads, such as `.yml`, `.json`
  or `.toml`.
- Keys are case-insensitive and converted to lowercase, including repo and
  stack names. A stack called `MyApp` is deployed as `myapp`.

## config.yaml

| Key | Type | Default | Description |
|---|---|---|---|
| `update_interval` | integer | `120` | Seconds to wait after an update of all stacks finishes before the next one starts. |
| `concurrency` | integer | `3` | Number of stacks updated in parallel. Stacks from the same repo are updated one at a time. Values of `0` or less are replaced by `3`. |
| `repos_path` | string | `repos` | Directory where repos are cloned, one subdirectory per repo name. A relative path is resolved against the working directory, not `CONFIGS_PATH`. |
| `auto_rotate` | boolean | `true` | Rename every config and secret that has a `file:` key to `<stack>-<key>-<hash>`, where `<hash>` is the first 8 hex characters of the MD5 hash of the file's (decrypted) content. Replaces any `name:` set in the compose file. |
| `sops_secrets_discovery` | boolean | `false` | Turn on sops secrets discovery for every stack. When `true`, the stack-level setting and every stack's `sops_files` are ignored. |
| `always_pull_containers` | boolean | `true` | `true` deploys with `--resolve-image always`, which queries the registry for every image and pulls it if its digest changed. `false` deploys with `--resolve-image changed`, which only pulls an image when its reference in the stack file changes. Stacks can override it. |
| `address` | string | `0.0.0.0:8080` | Address the web UI and HTTP API listen on. |
| `users` | map | none | Users of the web UI and HTTP API. See [Users](#users). |
| `repos` | map | none | Repos, in the format of `repos.yaml`. When set, `repos.yaml` isn't read. |
| `stacks` | map | none | Stacks, in the format of `stacks.yaml`. When set, `stacks.yaml` isn't read. |

## Users

Each key under `users` is a user name. Names are converted to lowercase, like
every other key.

| Key | Type | Required | Description |
|---|---|---|---|
| `password_hash` | string | yes | bcrypt hash of the password. |
| `role` | string | yes | `admin` or `readonly`. See the [HTTP API reference](http-api.md#authentication) for what each can do. |

SwarmCD exits at startup if a role or hash is invalid. To hash a password:

```bash
docker run --rm httpd:alpine htpasswd -nbB admin 'my password' | cut -d: -f2
```

When `users` is empty or missing, SwarmCD creates a user `admin` with the
`admin` role and a random password, and logs the password once, at the first
start:

```text
level=WARN msg="no users configured, generated an admin user; set users in config.yaml to replace it" username=admin password=...
```

The hash of that password, and the key that signs session cookies, are kept in
`<repos_path>/.swarm-cd-auth.json`. Delete that file to get a new password.
Unless `repos_path` is on a volume, a new container creates a new password.

## repos.yaml

Each top-level key is a repo name. It must be unique and is used as the name of
the directory the repo is cloned into, under `repos_path`.

| Key | Type | Required | Description |
|---|---|---|---|
| `url` | string | yes | HTTP(S) URL of the repo on the Git server. |
| `username` | string | with `password` or `password_file` | User name for HTTP basic authentication. |
| `password` | string | no | Password or personal access token. Takes precedence over `password_file`. |
| `password_file` | string | no | Path, inside the container, of a file containing the password or token. Spaces and newlines around it are trimmed. A relative path is resolved against the working directory. |

A repo with none of `username`, `password` and `password_file` is cloned
without authentication.

## stacks.yaml

Each top-level key is a stack name, used as the stack name in `docker stack deploy`.

| Key | Type | Required | Description |
|---|---|---|---|
| `repo` | string | yes | Name of the repo that holds the stack, as defined in `repos.yaml`. Write it in lowercase. |
| `branch` | string | yes | Branch to check out before deploying or updating the stack. |
| `compose_file` | string | yes | Path of the compose file, relative to the root of the repo. |
| `values_file` | string | no | Path of a values file, relative to the root of the repo. When set, the compose file is rendered as a Go template, with the values under `.Values`. |
| `sops_files` | list of strings | no | Paths of files to decrypt with sops before deploying, relative to the root of the repo. Ignored when secrets discovery is on for the stack. |
| `sops_secrets_discovery` | boolean | no (`false`) | Decrypt every file referenced with `file:` in the top-level `secrets` section of the compose file. Those paths are relative to the compose file. Secrets without `file:`, such as external secrets or secrets from a driver, are skipped. |
| `always_pull_containers` | boolean | no | Overrides the global `always_pull_containers` for this stack. When not set, the global value applies. |

## Deploy command

For each stack, on every update, SwarmCD runs the equivalent of:

```bash
docker stack deploy --detach --with-registry-auth \
  --resolve-image <always|changed> \
  -c <repos_path>/<repo>/<compose_file> \
  <stack>
```

The compose file passed to Docker is the result of templating and rotation.
SwarmCD doesn't pass `--prune`.

## Examples

### config.yaml

```yaml
# The interval in seconds that SwarmCD waits
# after updating all stacks before it starts again
update_interval: 120

# The number of stacks deployed in parallel.
# The sensible value depends on the setup, to prevent
# the swarm manager from overloading.
# NOTE: stacks on the same repo are NOT parallelized.
concurrency: 3

# The path where SwarmCD checks out repos
repos_path: repos/

# Automatically detect secrets to decrypt with SOPS
# in every stack
sops_secrets_discovery: false

# Automatically rotate configs and secrets
# when they change, by naming them
# <stack>-<key>-<hash of the content>
auto_rotate: true

# Whether to always pull container images when deploying stacks.
# When set to true (default), SwarmCD uses `--resolve-image always`
# which always queries the registry for images
# and pulls new images if the SHA has changed.
# When set to false, SwarmCD uses `--resolve-image changed`
# which only pulls images when you change the tag in the stack file.
# This is a global default that can be overridden per-stack.
always_pull_containers: true

# You can define repos here instead of
# defining a separate repos.yaml file
# repos:

# You can define stacks here instead of
# defining a separate stacks.yaml file
# stacks:

# The web UI address
address: 0.0.0.0:8080

# Users of the web UI and HTTP API, with bcrypt password hashes.
# Without users, SwarmCD generates an admin password and logs it.
users:
  admin:
    password_hash: "$2y$05$..."
    role: admin
  viewer:
    password_hash: "$2y$05$..."
    role: readonly
```

### repos.yaml

```yaml
# Here you define the repos you want to
# deploy stacks from

# The keys are repo names, which should be
# unique and are used as directory names
# when cloning these repos
repo-name:
  # The URL of the repo on the Git server
  url: "https://github.com/user/repo.git"
  # Username used for authentication
  username: user
  # Password or personal token
  password: ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
  # Recommended over `password`.
  # You can mount your password or token
  # to SwarmCD using docker secrets and
  # set this to the path of the password
  # file
  password_file: /path/to/password/file
```

### stacks.yaml

```yaml
# This file should contain all the stacks
# that you want SwarmCD to keep syncing

# Name of the stack, used in
# the stack deploy command as the stack name
stack-name:
  # The repo that contains the stack compose file
  # and other config files
  repo: repo-name
  # The branch to check out from the stack repo
  # before deploying or updating the stack
  branch: main
  # The path to the docker compose file where the stack
  # is defined, relative to the root of the repo
  compose_file: path/to/compose.yaml
  # Path to a values file to use when rendering
  # the compose file as a Go template, relative to the
  # root of the repo. If empty, the compose file is
  # treated as a regular compose file
  values_file: path/to/values.yaml
  # Paths to files encrypted using sops to decrypt
  # before updating the stack, relative to the root of the repo
  sops_files:
    - path/to/sops/encrypted/file
  # Enable the automatic secret discovery,
  # an alternative to sops_files
  sops_secrets_discovery: false
  # Override the global always_pull_containers setting
  # for this specific stack. When not set, uses the global
  # default. When set to true, always pulls new images.
  # When set to false, only pulls when image tags change in the stack file.
  always_pull_containers: false
```
