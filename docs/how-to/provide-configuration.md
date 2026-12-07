# Provide the configuration files

SwarmCD reads `config.yaml` (optional), `repos.yaml` and `stacks.yaml` when it
starts. This guide shows the ways to get these files into the SwarmCD container
and how to apply changes to them. For the keys they contain, see the
[configuration reference](../reference/configuration.md).

## Mount the files from the host

If your Swarm has a single manager node, bind-mount the files into `/app`,
SwarmCD's working directory:

```yaml
# docker-compose.yaml
version: '3.7'
services:
  swarm-cd:
    image: ghcr.io/m-adawi/swarm-cd:latest
    deploy:
      placement:
        constraints:
          - node.role == manager
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./repos.yaml:/app/repos.yaml:ro
      - ./stacks.yaml:/app/stacks.yaml:ro
```

## Use Swarm configs

A bind mount only works on the node that holds the files. If your Swarm has more
than one manager node, store the files as Swarm configs instead, so that they're
available on whichever manager runs SwarmCD:

```yaml
# docker-compose.yaml
version: '3.7'
services:
  swarm-cd:
    image: ghcr.io/m-adawi/swarm-cd:latest
    deploy:
      placement:
        constraints:
          - node.role == manager
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    configs:
      - source: stacks
        target: /app/stacks.yaml
        mode: 0400
      - source: repos
        target: /app/repos.yaml
        mode: 0400

configs:
  stacks:
    file: ./stacks.yaml
  repos:
    file: ./repos.yaml
```

## Mount a single directory

To mount one directory instead of each file, set `CONFIGS_PATH` to the
directory SwarmCD should read the files from:

```yaml
# docker-compose.yaml
version: '3.7'
services:
  swarm-cd:
    image: ghcr.io/m-adawi/swarm-cd:latest
    deploy:
      placement:
        constraints:
          - node.role == manager
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./configs:/app/configs:ro
    environment:
      - CONFIGS_PATH=/app/configs
```

> **NOTE**: this is a bind mount, so use it only if you have a single manager node.

> **NOTE**: `CONFIGS_PATH` only changes where the YAML files are read from.
> Relative paths inside them, such as `repos_path` or `password_file`, are still
> resolved against the working directory, `/app`.

## Put everything in config.yaml

To keep a single file, define repos and stacks in `config.yaml` under the `repos`
and `stacks` keys:

```yaml
# config.yaml
update_interval: 120
repos:
  swarm-cd-example:
    url: "https://github.com/m-adawi/swarm-cd-example.git"
stacks:
  nginx:
    repo: swarm-cd-example
    branch: main
    compose_file: nginx/compose.yaml
```

Mount it at `/app/config.yaml`. When `config.yaml` has a `repos` key, SwarmCD
doesn't read `repos.yaml`, and when it has a `stacks` key, SwarmCD doesn't read
`stacks.yaml`.

## Apply configuration changes

SwarmCD reads its configuration only when it starts. After changing a file,
restart SwarmCD:

- With bind mounts, force a restart of the service:

  ```bash
  docker service update --force swarm-cd_swarm-cd
  ```

- With Swarm configs, give the changed config a new name, because Swarm doesn't
  allow changing a config's content. Then deploy the SwarmCD stack again:

  ```yaml
  services:
    swarm-cd:
      configs:
        - source: stacks_v2
          target: /app/stacks.yaml
          mode: 0400
  configs:
    stacks_v2:
      file: ./stacks.yaml
  ```

  ```bash
  docker stack deploy --compose-file docker-compose.yaml swarm-cd
  ```

## Remove a stack

SwarmCD never removes stacks. To stop managing a stack and remove it from the Swarm:

1. Delete the stack from `stacks.yaml`.
2. Restart SwarmCD as described in [Apply configuration changes](#apply-configuration-changes).
3. Remove the stack:

   ```bash
   docker stack rm <stack-name>
   ```
