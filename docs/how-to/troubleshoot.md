# Troubleshoot a stack

This guide helps you find out why SwarmCD doesn't deploy a stack, or doesn't
start at all.

## Check the stack status

Open the UI at `http://<manager-ip>:8080` and log in. A stack whose last update
failed shows an **Error** line with the reason. The same information is
available as JSON:

```bash
curl -u <user>:<password> http://<manager-ip>:8080/stacks
```

An empty `Error` means the last update succeeded, and `Revision` is the commit
that was deployed. See the [HTTP API reference](../reference/http-api.md).

If a service in the stack doesn't start, the stack's health is `Degraded`. Open
the stack in the UI: the **Services** tab shows each task with its error, and
the **Logs** and **Events** tabs show what the services printed and what the
Swarm did. The same with Docker:

```bash
docker stack ps <stack-name> --no-trunc
```

## Read the logs

```bash
docker service logs swarm-cd_swarm-cd
```

For more detail, set `LOG_LEVEL=debug` on the SwarmCD service. SwarmCD then logs
each step of every stack update: pulling, rendering, decrypting, rotating and
deploying.

```yaml
services:
  swarm-cd:
    environment:
      - LOG_LEVEL=debug
```

## SwarmCD exits at startup

SwarmCD stops if it can't load its configuration or clone a repo. The reason is
the last line of the logs:

| Message | Fix |
|---|---|
| `could not read configuration file: ...` | Fix the syntax of `config.yaml`. |
| `could not read repos file: ...` | Provide `repos.yaml`, or `repos` in `config.yaml`, in the configuration directory. See [Provide the configuration files](provide-configuration.md). |
| `could not load stacks file: ...` | Provide `stacks.yaml`, or `stacks` in `config.yaml`, in the configuration directory. |
| `you must set username for the repo <repo>` | Add `username` to the repo. |
| `you must set one of password or password_file properties for the repo <repo>` | Add `password` or `password_file` to the repo, or remove `username` if the repo is public. |
| `could not read password file <path> for repo <repo>` | Check that the file is mounted at that path. |
| `could not clone repo <repo>: authentication failed` | Fix the credentials. See [Access private Git repositories](access-private-git-repos.md). |
| `error initializing <stack> stack, no such repo: <repo>` | Set `repo` to a repo name from `repos.yaml`, written in lowercase. |
| `entrypoint.sh: error: could not import GPG private key ...` | Check `SOPS_GPG_PRIVATE_KEY_FILE` or `SOPS_GPG_PRIVATE_KEY`. |

## A stack shows an error

| Error starts with | Fix |
|---|---|
| `could not pull <branch> branch in <repo> repo: authentication failed` | The credentials no longer work. Update them and restart SwarmCD. |
| `could not checkout branch <branch> in <repo>` | Check that the branch exists in the repo. |
| `could not read compose file` | Check `compose_file`. It's relative to the root of the repo. |
| `could not read <stack> stack values file` | Check `values_file`. It's relative to the root of the repo. |
| `could not parse <stack> stack compose file as a Go template` | Fix the template syntax. See [Render compose files from a template](template-compose-files.md). |
| `could not parse stack yaml` | Fix the YAML syntax of the compose file, as rendered. |
| `failed to decrypt one or more sops files for <stack> stack` | Check the key and the file list. See [Decrypt secrets with SOPS](decrypt-sops-secrets.md). |
| `could not rotate one or more config files of stack <stack>` or `... secret files ...` | A `file:` in the compose file's `configs` or `secrets` doesn't exist. Paths are relative to the compose file. |
| `invalid compose file` | Fix the `configs` or `secrets` section of the compose file. |
| `could not deploy stack <stack>` | Docker rejected the stack. The rest of the message is Docker's error. |

## Changes to stacks.yaml have no effect

SwarmCD reads its configuration only at startup. Restart it as described in
[Apply configuration changes](provide-configuration.md#apply-configuration-changes).
