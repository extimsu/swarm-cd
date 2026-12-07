# Connect to a remote Docker host

By default, SwarmCD talks to Docker through the mounted socket,
`/var/run/docker.sock`. You can use the `DOCKER_HOST` environment variable to
point SwarmCD to a remote Docker socket instead, be it in the same Swarm or a
different host.

## Set DOCKER_HOST

Set `DOCKER_HOST` on the SwarmCD service to the address of the Docker API, for
example `tcp://manager-1:2375`. SwarmCD then no longer needs the socket mount.

The Docker host must be a Swarm manager, because SwarmCD deploys stacks.

## Go through a socket proxy

In the following example, [docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy)
runs on a manager node and talks directly to the host socket, and SwarmCD
connects to the proxy. The proxy only allows the parts of the Docker API that
SwarmCD needs:

```yaml
version: '3.7'

services:
  socket_proxy:
    image: tecnativa/docker-socket-proxy:0.2.0
    deploy:
      placement:
        constraints:
          - node.role == manager
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    environment:
      TZ: Europe/Rome
      INFO: 1
      SERVICES: 1
      NETWORKS: 1
      SECRETS: 1
      CONFIGS: 1
      POST: 1

  swarm-cd:
    image: ghcr.io/m-adawi/swarm-cd:latest
    environment:
      DOCKER_HOST: tcp://socket_proxy:2375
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
