# HTTP API

SwarmCD serves the web UI and a JSON API on the address set by `address` in
`config.yaml` (default `0.0.0.0:8080`). Every request is logged.

## Authentication

Every route except `/`, `/ui`, `/assets/*`, `/login` and `/logout` needs one of:

- The `swarmcd_session` cookie that `POST /login` sets. It's valid for 24 hours,
  `HttpOnly` and `SameSite=Strict`, and `Secure` when the request came over
  HTTPS (directly, or with `X-Forwarded-Proto: https` from a proxy).
- HTTP basic authentication with a user's name and password, for scripts:
  `curl -u admin:<password> http://<host>:8080/stacks`.

Without either, routes answer `401`. Users and roles are set by `users` in
[`config.yaml`](configuration.md#users).

| Role | Can |
|---|---|
| `readonly` | Read every `GET` route, including logs and compose files. |
| `admin` | Also refresh, sync, roll back and delete stacks, and turn auto-sync on or off. |

Routes that change something answer `403` to a `readonly` user and require
`Content-Type: application/json`, even without a body. Other content types get
`415`. Errors are JSON: `{"error": "<message>"}`.

## Routes

| Method | Path | Role | Response |
|---|---|---|---|
| `GET` | `/` | none | Redirect (`302`) to `/ui`. |
| `GET` | `/ui` | none | Web UI page. |
| `GET` | `/assets/*` | none | Static files of the web UI. |
| `POST` | `/login` | none | Body `{"Username": "...", "Password": "..."}`. Sets the session cookie and returns `{"Username", "Role"}`. Wrong credentials get `401` after a one-second delay. |
| `POST` | `/logout` | none | Clears the session cookie. `204`. |
| `GET` | `/me` | any | `{"Username", "Role"}` of the caller. |
| `GET` | `/stacks` | any | Status of every stack. |
| `GET` | `/stacks/<name>/services` | any | Services of the stack in the Swarm, with their tasks. |
| `GET` | `/stacks/<name>/diff` | any | Last deployed compose file compared with the one at the head of the branch. |
| `GET` | `/stacks/<name>/history` | any | The last 10 deployments, newest first. |
| `GET` | `/stacks/<name>/logs?service=<id>&tail=<n>` | any | Last `tail` lines (default 200, at most 10000) of a service's logs, as text. The service must belong to the stack. |
| `GET` | `/stacks/<name>/events` | any | Service and container events of the stack from the last hour, newest first. |
| `POST` | `/stacks/<name>/refresh` | admin | Pull the branch and update the desired state without deploying. `204`. |
| `POST` | `/stacks/<name>/sync` | admin | Pull the branch and deploy it now. `204`. |
| `POST` | `/stacks/<name>/rollback` | admin | Body `{"Revision": "<revision from the history>"}`. Turn auto-sync off and deploy that revision. `204`. |
| `PUT` | `/stacks/<name>/autosync` | admin | Body `{"Enabled": true}` or `{"Enabled": false}`. `204`. |
| `DELETE` | `/stacks/<name>` | admin | Turn auto-sync off and run `docker stack rm`. `204`. |

A stack that isn't in the configuration gets `404`. Routes that query the Swarm
answer `503` when SwarmCD has no Docker connection. A failed refresh, sync,
rollback or delete answers `500` with the error, which is also recorded in the
stack's status and, for deployments, in its history.

## GET /stacks

Returns an array with one object per stack defined in the configuration, sorted
by name.

| Field | Type | Description |
|---|---|---|
| `Name` | string | Stack name. |
| `Error` | string | Error of the last operation on the stack. Empty if it succeeded. |
| `RepoURL` | string | `url` of the stack's repo, as in `repos.yaml`. |
| `Revision` | string | First 8 characters of the commit hash of the last successful deployment. Empty if the stack was never deployed or was deleted. |
| `DesiredRevision` | string | Commit at the head of the branch at the last pull. |
| `SyncStatus` | string | `Synced` when the rendered compose file at `DesiredRevision` equals the last deployed one, `OutOfSync` when it doesn't, `Unknown` before the first pull. |
| `AutoSync` | boolean | Whether the update loop deploys the stack. |
| `LastSynced` | string | Time of the last successful deployment. `0001-01-01T00:00:00Z` if never. |
| `Health` | string | `Healthy`, `Progressing` (a service is updating or rolling back), `Degraded` (a service runs fewer tasks than it should), `Missing` (no services in the Swarm) or `Unknown` (Docker can't be reached). |

Example:

```json
[
  {
    "Name": "nginx",
    "Error": "",
    "Revision": "1a2b3c4d",
    "RepoURL": "https://github.com/m-adawi/swarm-cd-example.git",
    "DesiredRevision": "1a2b3c4d",
    "SyncStatus": "Synced",
    "AutoSync": true,
    "LastSynced": "2026-12-14T10:00:00Z",
    "Health": "Healthy"
  }
]
```

The web UI requests `/stacks` every 5 seconds.

## GET /stacks/&lt;name&gt;/services

An array of services sorted by name, each with `ID`, `Name`, `Image`, `Mode`
(`replicated`, `global`, `replicated-job` or `global-job`), `Running` and
`Desired` task counts, `UpdateState` (empty unless an update ran), `Health`,
and `Tasks`. Each task has `ID`, `Slot`, `Node` (host name), `State`,
`DesiredState`, `Error`, `Message` and `Timestamp`, newest first. The Swarm
keeps a few old tasks per slot, so failed attempts show up too.

## GET /stacks/&lt;name&gt;/diff

| Field | Description |
|---|---|
| `DeployedRevision` | Revision of the last successful deployment. |
| `DesiredRevision` | Revision at the head of the branch. |
| `Deployed` | Compose file of the last successful deployment. |
| `Desired` | Compose file at the head of the branch. |
| `Lines` | Every line of `Desired`, prefixed with `+` when added, `-` when removed from `Deployed`, or a space when unchanged. |

Both compose files are taken after the template is rendered and before secrets
are decrypted and renamed, so a change to a secret's content alone doesn't show.

## GET /stacks/&lt;name&gt;/history

An array of deployments with `Time`, `Revision`, `Message` (first line of the
commit message), `Trigger` (`auto`, `sync`, `rollback` or `delete`), `User`
(empty for the update loop) and `Error`. The update loop only adds an entry when
the revision or the error differs from the previous entry.
