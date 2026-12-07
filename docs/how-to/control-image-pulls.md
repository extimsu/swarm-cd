# Control when images are pulled

By default, every time SwarmCD deploys a stack it asks the registry for the
current digest of each image. An image pushed again under the same tag, such as
`latest`, is rolled out on the next update.

## Only update images when the tag changes

To pull images only when you change an image reference in the stack file, set
`always_pull_containers` to `false` in `config.yaml`:

```yaml
# config.yaml
always_pull_containers: false
```

## Override the setting for one stack

Set `always_pull_containers` on a stack in `stacks.yaml`. It takes precedence
over the global setting; stacks that don't set it use the global one.

For example, to pull images only on tag changes except for one stack:

```yaml
# config.yaml
always_pull_containers: false
```

```yaml
# stacks.yaml
myapp:
  repo: my-repo
  branch: main
  compose_file: myapp/compose.yaml
  always_pull_containers: true
```

See [`always_pull_containers`](../reference/configuration.md#configyaml) for the
exact `docker stack deploy` options each value maps to.
