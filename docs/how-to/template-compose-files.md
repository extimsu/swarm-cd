# Render compose files from a template

SwarmCD can render a stack's compose file as a
[Go template](https://pkg.go.dev/text/template) before deploying it, using
values from a YAML file in the same repo.

## Write a values file

Add a values file to the repo, for example next to the compose file:

```yaml
# myapp/values.yaml
image_tag: "1.27"
replicas: 2
```

## Use the values in the compose file

The values are available under `.Values`:

```yaml
# myapp/compose.yaml
version: '3.7'
services:
  web:
    image: "nginx:{{ .Values.image_tag }}"
    deploy:
      replicas: {{ .Values.replicas }}
```

## Point the stack at the values file

Set `values_file` on the stack in `stacks.yaml`. Like `compose_file`, the path
is relative to the root of the repo:

```yaml
# stacks.yaml
myapp:
  repo: my-repo
  branch: main
  compose_file: myapp/compose.yaml
  values_file: myapp/values.yaml
```

Without `values_file`, SwarmCD deploys the compose file as it is.

The values file can't be encrypted with sops: SwarmCD reads it before decrypting
anything.

## Check the result

If the template is invalid, the stack's card in the UI shows an error such as
`could not parse myapp stack compose file as a Go template`.

A key that's missing from the values file renders as `<no value>`. SwarmCD also
treats a values file that isn't valid YAML as empty, so if a deployed stack has
`<no value>` where you expected a value, check the values file.
