# How SwarmCD works

SwarmCD brings the GitOps approach of tools like
[ArgoCD](https://argo-cd.readthedocs.io/en/stable/) to Docker Swarm. Git holds
the stack files that describe what should run on the Swarm, and SwarmCD keeps
deploying them, so that the Swarm follows whatever is on the branch.

## Pulling instead of pushing

SwarmCD polls the repos. Nothing outside the Swarm, such as a CI pipeline, needs
access to the Docker API, and SwarmCD needs no webhooks or inbound connections
from the Git server. The cost is latency: a commit reaches the Swarm only at the
next update.

## Startup

When it starts, SwarmCD reads its configuration, clones every repo into
`repos_path` (or opens the checkout if it already exists), and connects to
Docker. If any of this fails, SwarmCD exits instead of running with only some of
its stacks, so a configuration mistake shows up immediately as a failing service.

The configuration is read only at this point, so SwarmCD has to be restarted to
pick up changes to its own files. The checkouts live in the container's
filesystem, not in a volume, so a new container clones the repos again.

SwarmCD also keeps two files in `repos_path`: `.swarm-cd-state.json`, with the
deployment history and auto-sync setting of each stack, and
`.swarm-cd-auth.json`, with the session key. Put `repos_path` on a volume to keep
them across containers.

## The update loop

The first update starts as soon as SwarmCD is ready. In each update, every stack
is queued for a pool of `concurrency` workers. Once all stacks are done, SwarmCD
waits `update_interval` seconds and starts the next update. The time between two
deployments of a stack is therefore the interval plus the time the update took.

Stacks from the same repo are never processed at the same time. They share one
checkout, and each stack may check out a different branch and rewrite files in
it, so they take turns.

When a stack fails, SwarmCD records the error in that stack's status and moves
on. The next update tries again from scratch.

A stack with auto-sync turned off is still pulled and rendered in each update,
so its sync status stays current, but it isn't deployed.

## What happens to one stack

For each stack, a worker:

1. Checks out the stack's branch, discarding any local changes, and pulls it.
   This also restores files that the previous update decrypted or rewrote.
2. Reads the compose file.
3. If `values_file` is set, renders the compose file as a Go template with the values.
4. Parses the result as YAML.
5. Decrypts the sops files in place.
6. If `auto_rotate` is on, renames file-based configs and secrets after a hash of
   their content.
7. Writes the resulting compose file over the original one in the checkout.
8. Runs `docker stack deploy` with that file.

If every step succeeds, the stack's status gets the commit hash. Otherwise it
gets the error. Either way, the deployment goes into the stack's history when
its revision or error differs from the previous one. [Secrets, SOPS and rotation](secrets-and-rotation.md) explains
steps 5 and 6.

## Every update deploys every stack

SwarmCD doesn't check whether a repo changed. It deploys every stack in every
update, even when the commit is the same as last time.

This is cheap because `docker stack deploy` only updates services whose
specification changed. It also means that a service setting defined in the stack
file and changed by hand, for example with `docker service update`, is set back
to what the stack file says at the next update.

It is also how new images reach the Swarm. With `always_pull_containers` on,
SwarmCD deploys with `--resolve-image always`: Docker asks the registry for the
current digest of each image, and if an image was pushed again under the same
tag, the digest changes, so the service is updated. With it off, SwarmCD uses
`--resolve-image changed`, and images are only resolved again when their
reference changes in the stack file. The first gives automatic rollouts of
mutable tags such as `latest`. The second keeps deployments tied to Git and
spares the registry a request for every image in every update.

## Choosing the interval and concurrency

A shorter `update_interval` brings commits to the Swarm sooner, at the cost of a
Git pull for every stack and, with `always_pull_containers`, registry requests
for every image, in every update.

`concurrency` decides how many stacks are deployed at once. Each deployment is a
burst of API calls to the Swarm manager, so the sensible value depends on the
setup: high enough that an update finishes in reasonable time, low enough not to
overload the manager. Because stacks from the same repo take turns, a value
higher than the number of repos doesn't speed things up.

## Sync status and health

After each pull, SwarmCD compares the rendered compose file (after step 3) with
the one it last deployed. The stack is `Synced` when they are equal and
`OutOfSync` when they differ, for example while auto-sync is off or after a
deployment failed. The comparison is against what SwarmCD deployed, not against
the Swarm, so a service changed by hand still shows as `Synced`.

Health comes from the Swarm: a stack is `Degraded` when one of its services runs
fewer tasks than it should, `Progressing` while a service is being updated, and
`Missing` when it has no services. SwarmCD deploys with `--detach`, so a
successful deployment can still lead to a degraded stack.

## Manual actions

Admins can act on a stack from the UI or the API:

- **Refresh** pulls the branch and updates the sync status without deploying.
- **Sync** pulls and deploys now, without waiting for the next update. It works
  whether auto-sync is on or off.
- **Rollback** deploys a revision from the history, checked out from Git, and
  turns auto-sync off, so that the next update doesn't deploy the head of the
  branch again. Turn auto-sync back on, or sync, to return to the branch.
- **Delete** turns auto-sync off and runs `docker stack rm`. The stack stays in
  SwarmCD, as `Missing`, until it is synced again or removed from `stacks.yaml`.

Manual actions take the same per-repo lock as the update loop, so they wait for
an update of a stack from the same repo to finish.

## What SwarmCD doesn't do

- It doesn't remove stacks deleted from `stacks.yaml`; they keep running. Delete
  them from the UI first.
- It doesn't remove services. SwarmCD doesn't pass `--prune`, so a service
  deleted from a compose file keeps running.
- It doesn't react to pushes. There are no webhooks; changes arrive with the
  next update, or with a manual sync.
- It doesn't watch its own configuration files.
