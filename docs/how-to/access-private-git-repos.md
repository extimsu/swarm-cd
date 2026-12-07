# Access private Git repositories

SwarmCD clones repos over HTTP(S) with a user name and a password or personal
access token. This guide stores the token in a Docker secret.

## Create a token

On your Git server, create a personal access token that can read the
repository. On GitHub, a fine-grained token with read-only access to
**Contents** is enough.

Save the token in a file next to your SwarmCD compose file:

```bash
printf '%s' 'ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx' > git-token.txt
```

## Mount the token as a secret

Add the secret to the SwarmCD service. Docker mounts it at `/run/secrets/git-token`:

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
      - git-token
secrets:
  git-token:
    file: git-token.txt
```

## Point the repo at the secret

Set `username` and `password_file` on the repo in `repos.yaml`:

```yaml
# repos.yaml
my-private-repo:
  url: "https://github.com/my-org/my-private-repo.git"
  username: my-user
  password_file: /run/secrets/git-token
```

SwarmCD trims spaces and newlines around the token in the file.

You can put the token directly in `repos.yaml` with `password` instead of
`password_file`, but then anyone who can read `repos.yaml` can read the token.
If you set both, SwarmCD uses `password`.

## Check the connection

Deploy SwarmCD again, then check its logs:

```bash
docker service logs swarm-cd_swarm-cd
```

SwarmCD clones every repo when it starts. If the credentials are wrong, it
exits with a message such as:

```text
could not clone repo my-private-repo: authentication failed
```

If the credentials stop working later, the stacks of that repo show
`authentication failed` in the UI.
