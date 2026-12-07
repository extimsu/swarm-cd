# SwarmCD documentation

## Tutorials

Learn SwarmCD by using it.

- [Deploy your first stack](tutorials/deploy-your-first-stack.md): run SwarmCD on a Swarm,
  deploy a stack from Git and watch it update when you push a change.

## How-to guides

Steps for specific tasks.

- [Provide the configuration files](how-to/provide-configuration.md): get `config.yaml`, `repos.yaml`
  and `stacks.yaml` into SwarmCD, and apply changes to them.
- [Access private Git repositories](how-to/access-private-git-repos.md): authenticate with a user name and token.
- [Decrypt secrets with SOPS](how-to/decrypt-sops-secrets.md): deploy stacks whose secrets are encrypted in Git.
- [Render compose files from a template](how-to/template-compose-files.md): fill a compose file from a values file.
- [Control when images are pulled](how-to/control-image-pulls.md): always roll out new images, or only on tag changes.
- [Connect to a remote Docker host](how-to/use-remote-docker-host.md): use `DOCKER_HOST` or a socket proxy.
- [Pull images from private registries](how-to/pull-from-private-registries.md): give SwarmCD registry credentials.
- [Troubleshoot a stack](how-to/troubleshoot.md): find out why a stack isn't deployed.
- [Contribute to SwarmCD](how-to/contribute.md): build, test and run SwarmCD from source.

## Reference

Technical descriptions.

- [Configuration files](reference/configuration.md): every key in `config.yaml`, `repos.yaml` and `stacks.yaml`.
- [Environment variables](reference/environment-variables.md): variables SwarmCD and its image read.
- [Docker image](reference/docker-image.md): tags, platforms, file layout and entrypoint.
- [HTTP API](reference/http-api.md): routes served by SwarmCD.
- [Source tree](reference/source-tree.md): repository layout, npm scripts and CI pipeline.

## Explanation

Background and design.

- [How SwarmCD works](explanation/how-swarmcd-works.md): the update loop and what happens to each stack.
- [Secrets, SOPS and rotation](explanation/secrets-and-rotation.md): how SwarmCD handles configs and secrets.
- [Security considerations](explanation/security.md): what access SwarmCD has and what it exposes.
