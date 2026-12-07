# Secrets, SOPS and rotation

Two features deal with Swarm configs and secrets: automatic rotation, which lets
their content change, and sops decryption, which lets secrets live encrypted in
Git.

## Why configs and secrets need new names

Swarm configs and secrets can't be changed once created. If a compose file keeps
the same config name while the file behind it changes, `docker stack deploy`
fails, because Docker refuses to update the config. The usual workaround is to
put a version in the name and bump it by hand on every change.

With `auto_rotate` on, which is the default, SwarmCD does this for you. It
names every config and secret after its content:

```text
<stack>-<key>-<hash>
```

`<hash>` is the first 8 hex characters of the MD5 hash of the file. As long as
the file doesn't change, the name stays the same and Docker leaves the service
alone. When the file changes, the name changes, Docker creates a new config or
secret, and the services that use it are updated. MD5 is used here only to
detect changes.

A few consequences follow:

- Only configs and secrets defined with `file:` are renamed. External ones, and
  secrets provided by a driver, aren't in the repo, so SwarmCD leaves them alone.
- A `name:` set in the compose file is replaced.
- The old configs and secrets stay in the Swarm. `docker stack rm` removes them
  with the stack.

## Where decryption happens

SwarmCD embeds the sops library. In every update, it decrypts the sops files of
the stack in place, in its checkout of the repo, before rotation and deployment.
At the start of the next update, checking out the branch again restores the
encrypted files from Git, and they're decrypted again.

sops encrypts structured files value by value, so SwarmCD has to know each
file's format. It picks it from the extension, as the sops command line does by
default: `.yaml` and `.yml` as YAML, `.json` as JSON, `.ini` as INI, `.env` as
dotenv, and anything else as a binary file.

Because rotation runs after decryption, the hash is taken of the decrypted
content. Encrypting a file again with sops changes the encrypted file but not
its content, so it doesn't cause a rotation.

## Listing files or discovering them

There are two ways to tell SwarmCD what to decrypt.

`sops_files` is an explicit list, with paths relative to the root of the repo.
You decide exactly what is decrypted, and the files can be anything in the
repo, including files used as configs.

`sops_secrets_discovery` saves maintaining that list. SwarmCD decrypts every
file that the compose file's top-level `secrets` section references with
`file:`, resolving the paths relative to the compose file, the same way Docker
does. In exchange, every such file must be encrypted with sops, and configs are
never decrypted.

The global `sops_secrets_discovery` in `config.yaml` acts as a policy for the
whole installation. When it's on, it applies to every stack, and a stack can't
turn it off. When discovery is on for a stack, globally or for that stack, it
replaces `sops_files` instead of adding to it.

## Limits

- The values file used for templating is read before decryption, so it can't
  be encrypted with sops.
- Discovery only looks at secrets. An encrypted file used as a config has to be
  listed in `sops_files`.
