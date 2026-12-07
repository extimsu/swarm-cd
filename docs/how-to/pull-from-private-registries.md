# Pull images from private registries

SwarmCD passes registry credentials to the Swarm when it deploys a stack. You
provide them in a Docker client config file, `~/.docker/config.json`.

## Create the Docker config file

Encode your credentials with base64 (here we use `printf` to avoid the trailing newline):

```shell
printf 'username:password' | base64
```

Create the config file with the output:

```json
// docker-config.json
{
    "auths": {
        "my.registry.example": {
            "auth": "(base64 output here)"
        }
    }
}
```

## Mount the file in the container

Add the file as a secret and mount it at `/root/.docker/config.json`:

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
    secrets:
      - source: docker-config
        target: /root/.docker/config.json
secrets:
  docker-config:
    file: docker-config.json
```

The image runs SwarmCD as `root`. If you run SwarmCD as another user, mount the
file at `.docker/config.json` in that user's home directory instead, or set
`DOCKER_CONFIG` to the directory that contains `config.json`.
