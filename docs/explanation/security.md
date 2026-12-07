# Security considerations

SwarmCD sits between your Git repos and your Swarm, which gives it a lot of
access. This page describes what it can do, what it stores and what it exposes.

## Docker API access

To deploy stacks, SwarmCD needs the Docker API of a Swarm manager. Access to
that API is equivalent to root access on the Swarm's nodes: whoever can create
services can run containers that bind-mount the host's filesystem.

Mounting the socket with `:ro`, as in the examples, doesn't limit this. It only
makes the socket file read-only; API calls, including the ones that create
services, still go through. A socket proxy such as docker-socket-proxy narrows
the API to the parts SwarmCD needs, but those parts include creating services.

The same applies to the repos SwarmCD watches: anyone who can push to a watched
branch can deploy anything to the Swarm. Protect those branches like you would
protect access to the Swarm itself.

## Git credentials

SwarmCD authenticates to Git servers with HTTP basic authentication. A
`password` written in `repos.yaml` can be read by anyone who can read that file
or the Swarm config holding it. A `password_file` pointing to a Docker secret
keeps the token in the Swarm's secret store, which is why it's recommended.

The repo URL is shown in the UI and returned by the API, so don't put
credentials in `url`.

## Decrypted secrets

SwarmCD writes decrypted sops files into its checkout, inside the container.
They stay there until the next update restores the encrypted versions from Git.
The age or GPG key is in the container too. Anyone who can run commands in the
SwarmCD container or read its filesystem can read both.

## Registry credentials

SwarmCD deploys with `--with-registry-auth`, which sends the registry
credentials from its Docker config to the Swarm, so that every node can pull
the images. Any registry login you give SwarmCD is therefore available to the
Swarm's nodes.

## Web UI and API

The web UI and the `/stacks` API have no authentication. They show stack names,
repo URLs, commit hashes and error messages, which can include file paths and
details from Git or Docker. Don't publish port 8080 to untrusted networks:
restrict it with a firewall, or put SwarmCD behind a reverse proxy that handles
authentication.
