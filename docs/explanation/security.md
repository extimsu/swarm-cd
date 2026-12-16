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

The web UI and the API need a login. Users are defined in `config.yaml` with a
bcrypt hash of their password and one of two roles:

- `readonly` users see everything the UI shows: stack status, services and
  tasks, history, rendered compose files, events and service logs. Compose
  files can hold values from the values file, and logs hold whatever the
  services print, so treat this role as access to that data.
- `admin` users can also deploy, roll back and delete stacks. Through the
  compose files in the repos, that is the same as access to the Swarm (see
  [Docker API access](#docker-api-access)).

When no users are configured, SwarmCD generates an `admin` password and logs it
once. Anyone who can read SwarmCD's logs at that moment can log in, so set
`users` for anything beyond a first try.

Sessions are signed cookies that last 24 hours. The signature covers the user's
password hash, so changing a password and restarting SwarmCD ends that user's
sessions. Removing a user and restarting ends them too. The signing key and the
generated password hash are stored in `<repos_path>/.swarm-cd-auth.json` with
mode `0600`.

Cross-site requests can't trigger actions: the session cookie is
`SameSite=Strict`, and every route that changes something requires a JSON
content type, which browsers only send cross-site after a CORS check that
SwarmCD never allows.

Wrong passwords are throttled to about one guess a second for the whole server,
with no lockout. That makes guessing slow, but it also means anyone can slow
down logins for everyone. Serve the UI over HTTPS, through a reverse proxy that
terminates TLS, so passwords and cookies aren't sent in clear text. Don't publish
port 8080 to untrusted networks.
