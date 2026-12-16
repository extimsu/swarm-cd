# Contribute to SwarmCD

This guide shows how to build, test and run SwarmCD from source. For the layout
of the code and the CI pipeline, see the [source tree reference](../reference/source-tree.md).

## Install the tools

- [Go](https://go.dev/dl/) 1.26 or later (CI uses 1.27)
- [Node.js](https://nodejs.org/en/download/package-manager) 24, for the UI
- `git`
- Docker, to build the image and to run SwarmCD against a Swarm

## Run the Go tests

From the root of the repo:

```bash
go test ./...
```

To see test coverage:

```bash
go test -cover ./...
```

Some tests build the SwarmCD binary and create Git repos, so the Go toolchain
and `git` must be on your `PATH`.

## Run the checks

CI runs these on every pull request. Run them before you push. From the root of
the repo:

```bash
go mod tidy -diff
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run
go test -race ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

In order: `go.mod` and `go.sum` are tidy; golangci-lint passes, including gofmt,
vet and the gosec security checks; the tests pass with the race detector; and
govulncheck finds no known vulnerability in code SwarmCD calls.

Then in `ui/`:

```bash
npm run format:check   # Prettier; `npm run format` fixes it
npm run build          # ESLint, type check and build
npm run coverage       # tests
npm audit --audit-level=high
```

The lint configuration is in `.golangci.yml` and `ui/eslint.config.js`.

The security workflow also runs CodeQL and Trivy. To run Trivy locally, build
the image and scan it:

```bash
docker build -t swarm-cd:scan .
trivy image --severity HIGH,CRITICAL --ignore-unfixed swarm-cd:scan
trivy fs --scanners secret,misconfig --severity HIGH,CRITICAL --skip-dirs ui/node_modules .
```

Trivy reads accepted findings from `.trivyignore`. Add an entry there only with
a comment that explains why the finding doesn't apply.

## Build and run the backend

Build the binary:

```bash
go build -o swarm-cd ./cmd
```

SwarmCD needs its configuration files and access to a Docker Swarm manager. Put
`repos.yaml` and `stacks.yaml` in a directory, then run:

```bash
CONFIGS_PATH=/path/to/configs LOG_LEVEL=debug ./swarm-cd
```

SwarmCD clones the repos into `./repos` and serves the HTTP API on port 8080.
Without `users` in `config.yaml`, it logs a generated `admin` password at the
first start; use it with, for example, `curl -u admin:<password>
localhost:8080/stacks`.

The UI page at `/ui` is served from `./ui` relative to the working directory,
which only holds the built UI inside the Docker image. To work on the UI, use
its development server instead: it sends API calls to the SwarmCD on port 8080.

## Work on the UI

See the [UI README](../../ui/README.md) to run the development server, the UI
tests and the linter.

## Build the Docker image

```bash
docker build -t swarm-cd:dev .
```

The build runs the UI linter, so lint errors make the build fail.

## Write commit messages

Releases are created automatically from the commit messages on `main`, so write
them in the [Conventional Commits](https://www.conventionalcommits.org/) format,
for example `fix: ignore secrets handled with plugins`.
