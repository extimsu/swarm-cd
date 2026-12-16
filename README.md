# SwarmCD

[![CI](https://github.com/m-adawi/swarm-cd/actions/workflows/docker-ci.yaml/badge.svg?branch=main)](https://github.com/m-adawi/swarm-cd/actions/workflows/docker-ci.yaml)
[![Security](https://github.com/m-adawi/swarm-cd/actions/workflows/security.yaml/badge.svg?branch=main)](https://github.com/m-adawi/swarm-cd/actions/workflows/security.yaml)
[![Release](https://img.shields.io/github/v/release/m-adawi/swarm-cd)](https://github.com/m-adawi/swarm-cd/releases/latest)
[![License: GPL-3.0](https://img.shields.io/github/license/m-adawi/swarm-cd)](LICENSE)

A declarative GitOps and Continuous Deployment tool for Docker Swarm.

Inspired by [ArgoCD](https://argo-cd.readthedocs.io/en/stable/).

![SwarmCD UI](https://raw.githubusercontent.com/m-adawi/swarm-cd/main/assets/ui.png)

SwarmCD watches the Git repositories that hold your stack files and keeps your
Docker Swarm stacks in sync with them:

- Deploys stacks from any number of Git repositories, public or private.
- Decrypts secrets encrypted with [sops](https://github.com/getsops/sops) before deploying.
- Renders compose files as Go templates from a values file.
- Rotates Swarm configs and secrets automatically when their content changes.
- Rolls out new images pushed under an existing tag.
- Has a web UI, with login and roles, that shows the sync status, health,
  services, tasks, history, diff, logs and events of every stack, and lets
  admins sync, roll back and delete stacks.

## Quickstart

In this example, we deploy the `nginx` stack from the
[swarm-cd-example](https://github.com/m-adawi/swarm-cd-example) repo.
Run everything on a Swarm manager node.

Add the repo to `repos.yaml`:

```yaml
# repos.yaml
swarm-cd-example:
  url: "https://github.com/m-adawi/swarm-cd-example.git"
```

Define the stack in `stacks.yaml`:

```yaml
# stacks.yaml
nginx:
  repo: swarm-cd-example
  branch: main
  compose_file: nginx/compose.yaml
```

Deploy SwarmCD with this compose file:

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
    ports:
      - "8080:8080"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./repos.yaml:/app/repos.yaml:ro
      - ./stacks.yaml:/app/stacks.yaml:ro
```

```bash
docker stack deploy --compose-file docker-compose.yaml swarm-cd
```

SwarmCD deploys the `nginx` stack, then every 120 seconds pulls the `main`
branch and deploys the stack again from it.
Open `http://<manager-ip>:8080` to see the status of the stack.

New to SwarmCD? The [tutorial](https://github.com/m-adawi/swarm-cd/blob/main/docs/tutorials/deploy-your-first-stack.md)
walks you through this setup and shows a change being rolled out.

## Documentation

The full documentation is in [docs](https://github.com/m-adawi/swarm-cd/blob/main/docs/README.md):

- [Tutorial](https://github.com/m-adawi/swarm-cd/blob/main/docs/README.md#tutorials): deploy your first stack.
- [How-to guides](https://github.com/m-adawi/swarm-cd/blob/main/docs/README.md#how-to-guides):
  private repos, SOPS secrets, templating, image pulls, remote Docker hosts, private registries, troubleshooting.
- [Reference](https://github.com/m-adawi/swarm-cd/blob/main/docs/README.md#reference):
  configuration files, environment variables, Docker image, HTTP API.
- [Explanation](https://github.com/m-adawi/swarm-cd/blob/main/docs/README.md#explanation):
  how SwarmCD works, secrets and rotation, security.

## Contributing

Read the [contributing guide](https://github.com/m-adawi/swarm-cd/blob/main/.github/CONTRIBUTING.md),
then [Contribute to SwarmCD](https://github.com/m-adawi/swarm-cd/blob/main/docs/how-to/contribute.md)
to set up the tools and run the checks.

## Security

To report a vulnerability, follow the [security policy](https://github.com/m-adawi/swarm-cd/blob/main/SECURITY.md).
Don't open a public issue.

## License

SwarmCD is licensed under the [GNU General Public License v3.0](https://github.com/m-adawi/swarm-cd/blob/main/LICENSE).
