# HTTP API

SwarmCD serves the web UI and a JSON API on the address set by `address` in
`config.yaml` (default `0.0.0.0:8080`).

## Routes

| Method | Path | Response |
|---|---|---|
| `GET` | `/` | Redirect (`302`) to `/ui`. |
| `GET` | `/ui` | Web UI page. |
| `GET` | `/assets/*` | Static files of the web UI. |
| `GET` | `/stacks` | Status of every stack, as JSON. |

None of the routes require authentication. Every request is logged.

## GET /stacks

Returns an array with one object per stack defined in the configuration, sorted
by name. If there are no stacks, the response is `null`.

| Field | Type | Description |
|---|---|---|
| `Name` | string | Stack name. |
| `Error` | string | Error of the last update. Empty if the last update succeeded. |
| `RepoURL` | string | `url` of the stack's repo, as in `repos.yaml`. |
| `Revision` | string | First 8 characters of the commit hash of the last successful update. Empty until the first update succeeds. |

Example:

```json
[
  {
    "Error": "",
    "Name": "nginx",
    "RepoURL": "https://github.com/m-adawi/swarm-cd-example.git",
    "Revision": "1a2b3c4d"
  },
  {
    "Error": "failed to decrypt one or more sops files for nginx-ssl stack: ...",
    "Name": "nginx-ssl",
    "RepoURL": "https://github.com/m-adawi/swarm-cd-example.git",
    "Revision": ""
  }
]
```

The web UI requests `/stacks` every 5 seconds.
