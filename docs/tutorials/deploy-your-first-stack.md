# Deploy your first stack

In this tutorial, we use SwarmCD to deploy an nginx stack from a Git repository
to a Docker Swarm. Then we push a change to the repository and watch SwarmCD
roll it out.

## Before you start

You need:

- A machine running Docker in Swarm mode. A single node is enough. If Docker
  isn't in Swarm mode yet, run `docker swarm init`.
- A GitHub account and `git`.

Run every command in this tutorial on the Swarm manager node.

## Step 1: Fork the example repo

Fork [swarm-cd-example](https://github.com/m-adawi/swarm-cd-example) to your
GitHub account. You'll push a change to your fork later.

The stack we deploy lives in the `nginx` directory of the repo:

```text
nginx/
├── compose.yaml
└── configs/
    └── nginx.conf
```

## Step 2: Write the SwarmCD configuration

Create a directory for the SwarmCD files and move into it:

```bash
mkdir swarm-cd
cd swarm-cd
```

Create `repos.yaml` with the URL of your fork. Replace `<your-user>` with your
GitHub user name:

```yaml
# repos.yaml
swarm-cd-example:
  url: "https://github.com/<your-user>/swarm-cd-example.git"
```

Create `stacks.yaml` with one stack called `nginx`, deployed from
`nginx/compose.yaml` on the `main` branch:

```yaml
# stacks.yaml
nginx:
  repo: swarm-cd-example
  branch: main
  compose_file: nginx/compose.yaml
```

Create `config.yaml` so that SwarmCD checks for changes every 30 seconds
instead of every 120:

```yaml
# config.yaml
update_interval: 30
```

## Step 3: Deploy SwarmCD

Create `docker-compose.yaml`:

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
    ports:
      - "8080:8080"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./config.yaml:/app/config.yaml:ro
      - ./repos.yaml:/app/repos.yaml:ro
      - ./stacks.yaml:/app/stacks.yaml:ro
```

Deploy it as a stack called `swarm-cd`:

```bash
docker stack deploy --compose-file docker-compose.yaml swarm-cd
```

Check the service:

```bash
docker service ls --filter name=swarm-cd
```

Once SwarmCD is running, the `REPLICAS` column shows `1/1`.

## Step 4: Watch the first deploy

Follow the SwarmCD logs:

```bash
docker service logs --follow swarm-cd_swarm-cd
```

After a few seconds, a line with `msg="nginx stack updates check done"` appears.
Press `Ctrl+C` and list the stacks:

```bash
docker stack ls
```

You now have two stacks: `nginx` and `swarm-cd`.

SwarmCD created the nginx config with a name that ends in a hash of the file's
content:

```bash
docker config ls --filter name=nginx-config
```

The output shows one config, named `nginx-config-` followed by eight characters.

## Step 5: Open the UI

Open `http://<manager-ip>:8080` in a browser. You see a card for the `nginx` stack:

- **Revision** is the start of the hash of the commit SwarmCD deployed.
- **Repo URL** is your fork.

If the deployment had failed, the card would also show an **Error** line.

Compare the revision with the latest commit in your fork:

```bash
git ls-remote https://github.com/<your-user>/swarm-cd-example.git main
```

The first eight characters of the hash match the revision in the UI.

## Step 6: Push a change

Clone your fork:

```bash
cd ..
git clone https://github.com/<your-user>/swarm-cd-example.git
cd swarm-cd-example
```

Open `nginx/configs/nginx.conf` and change this line:

```text
    server_name www.example.com;
```

to:

```text
    server_name www.example.org;
```

Commit and push the change:

```bash
git commit -am "Change nginx server name"
git push
```

Keep the UI open. Within a minute, the revision on the `nginx` card changes
to the commit you just pushed. The page refreshes by itself.

List the nginx configs again:

```bash
docker config ls --filter name=nginx-config
```

There are now two configs with different hashes. Check which one the nginx
service uses:

```bash
docker service inspect nginx_nginx --format '{{range .Spec.TaskTemplate.ContainerSpec.Configs}}{{.ConfigName}}{{end}}'
```

It prints the name of the new config: SwarmCD noticed the file changed and
updated the service.

## Step 7: Clean up

Remove SwarmCD first, so that it doesn't deploy nginx again, then remove the
nginx stack:

```bash
docker stack rm swarm-cd
docker stack rm nginx
```

SwarmCD never removes stacks by itself, so `docker stack rm nginx` is needed
even after SwarmCD is gone.

## Next steps

- Use your own repos, including private ones: [Access private Git repositories](../how-to/access-private-git-repos.md).
- Keep secrets encrypted in Git: [Decrypt secrets with SOPS](../how-to/decrypt-sops-secrets.md).
- Learn what SwarmCD does on every update: [How SwarmCD works](../explanation/how-swarmcd-works.md).
