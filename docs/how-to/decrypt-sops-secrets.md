# Decrypt secrets with SOPS

You can use [sops](https://github.com/getsops/sops) to encrypt secrets in Git
repos and have SwarmCD decrypt them before it deploys or updates a stack.

This guide assumes the files are already encrypted with sops, using
[age](https://github.com/FiloSottile/age) or GPG. The examples use the
`nginx-ssl` stack of the [example repo](https://github.com/m-adawi/swarm-cd-example),
which has two encrypted files in `nginx-ssl/secrets/`.

## Choose the files to decrypt

Either list the files, or let SwarmCD find them.

### List the files

Set `sops_files` on the stack in `stacks.yaml`. Paths are relative to the root
of the repo:

```yaml
# stacks.yaml
nginx-ssl:
  repo: swarm-cd-example
  branch: main
  compose_file: nginx-ssl/compose.yaml
  sops_files:
    - nginx-ssl/secrets/www.example.com.crt
    - nginx-ssl/secrets/www.example.com.key
```

### Let SwarmCD find the files

Instead of listing every file, set `sops_secrets_discovery: true`:

- in `stacks.yaml`, for one stack:

  ```yaml
  # stacks.yaml
  nginx-ssl:
    repo: swarm-cd-example
    branch: main
    compose_file: nginx-ssl/compose.yaml
    sops_secrets_discovery: true
  ```

- or in `config.yaml`, for every stack:

  ```yaml
  # config.yaml
  sops_secrets_discovery: true
  ```

SwarmCD then decrypts every file referenced with `file:` in the top-level
`secrets:` section of the compose file. Keep in mind:

- if the global setting is `true`, a stack can't turn discovery off.
- when discovery is on for a stack, its `sops_files` setting is ignored.
- every discovered file must be encrypted with sops, or the stack fails to deploy.

## Give SwarmCD the key

Set the environment variables that sops needs to decrypt the files. They depend
on the backend you used to encrypt them.

### age

Mount the age key file into the container and set `SOPS_AGE_KEY_FILE` to its
path. You can also put the key itself in `SOPS_AGE_KEY`.

### GPG

Mount the file containing your GPG private key into the container and set
`SOPS_GPG_PRIVATE_KEY_FILE` to its path. You can also put the key itself in
`SOPS_GPG_PRIVATE_KEY`. The image's entrypoint imports the key when the
container starts. If both variables are set, it uses the file.

### Example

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
    secrets:
      - source: age
        target: /secrets/age.key # or /secrets/private.gpg
    environment:
      - SOPS_AGE_KEY_FILE=/secrets/age.key
      # or
      # - SOPS_GPG_PRIVATE_KEY_FILE=/secrets/private.gpg
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./repos.yaml:/app/repos.yaml:ro
      - ./stacks.yaml:/app/stacks.yaml:ro
secrets:
  age:
    file: age.key
```

SwarmCD now decrypts the files every time before it updates the stack.

## Check the result

Open the UI. If decryption fails, the stack's card shows an error that starts
with:

```text
failed to decrypt one or more sops files for nginx-ssl stack
```

If the GPG key can't be imported, the container exits at startup and its logs
show `entrypoint.sh: error: could not import GPG private key`.
