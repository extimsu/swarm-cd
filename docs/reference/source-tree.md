# Source tree

## Repository layout

| Path | Content |
|---|---|
| `cmd/` | `main` package: loads the configuration, starts the update loop and the web server. |
| `swarmcd/` | Update loop, Git repo handling, compose file rendering, secret decryption, config and secret rotation, stack deployment, manual actions, deployment history and Swarm queries for services, logs and events. |
| `util/` | Configuration loading, logging, sops decryption. |
| `web/` | HTTP routes and handlers, login and sessions. |
| `internal/` | Test helpers. |
| `e2e/` | End-to-end tests that build and run the SwarmCD binary. |
| `ui/` | Web UI. |
| `docs/` | Documentation. |
| `assets/` | Images used in the README. |
| `Dockerfile` | Multi-stage build: UI with Node 24, binary with Go 1.27, final image on Alpine 3.25. |
| `.github/` | CI workflows, Dependabot configuration, issue and pull request templates, contributing guide. |
| `.golangci.yml` | Go linter configuration, including the gosec security checks. |
| `.trivyignore` | Trivy findings accepted on purpose, each with its reason. |
| `entrypoint.sh` | Image entrypoint, imports the GPG key for sops. |

## UI layout

The UI is a React app built with Vite and the Chakra UI components.

```text
ui/
├── src/
│   ├── components/   # React components: login page, stack list, stack page
│   ├── hooks/        # useApi, which fetches and polls API routes
│   ├── api.ts        # API client and response types
│   ├── App.tsx       # Login check, routing between the stack list and stack pages
│   └── main.tsx      # Entry point
├── tests/            # Vitest tests and setup
├── index.html        # HTML entry point for Vite
├── package.json      # Project metadata and scripts
├── vite.config.ts    # Vite configuration, including the API proxy of the dev server
└── vitest.config.ts  # Vitest configuration
```

## npm scripts

Run them from the `ui` directory.

| Command | Description |
|---|---|
| `npm run dev` | Start the Vite development server. It sends API calls to a SwarmCD running on `localhost:8080`. |
| `npm run build` | Lint, type-check and build the UI into `dist/`. |
| `npm run lint` | Run ESLint. Any warning fails. |
| `npm run format` | Format the code with Prettier. |
| `npm run format:check` | Check the formatting without changing files. |
| `npm run preview` | Serve the built UI from `dist/`. |
| `npm test` | Run the Vitest tests once. |
| `npm run coverage` | Run the Vitest tests with coverage. |

## CI pipeline

There are three workflows in `.github/workflows/`.

**`ci.yaml`** runs on every pull request, and as the first stage of
`docker-ci.yaml`.

| Job | What it does |
|---|---|
| Go | Checks that `go.mod` is tidy, runs golangci-lint (gofmt, vet, staticcheck, errcheck, gosec and others), then `go test -race` with coverage, on Go 1.27. |
| UI | `npm ci`, Prettier check, `npm run build` (ESLint, type check, Vite build) and `npm run coverage`, on Node 24. |

**`security.yaml`** runs on every pull request, on pushes to `main`, weekly and
by hand.

| Job | What it does |
|---|---|
| CodeQL | Static analysis of the Go and TypeScript code with the `security-extended` queries. Results appear in the repository's **Security** tab. |
| Go vulnerabilities | `govulncheck`, which reports known vulnerabilities in the standard library and in modules, but only in code that SwarmCD calls. |
| npm audit | Fails on high or critical advisories in the UI dependencies. |
| Trivy | Scans the repository for secrets and Dockerfile misconfigurations, then builds the image and scans it for vulnerabilities that have a fix. |
| Workflow audit | `zizmor` checks the workflows for template injection, over-broad permissions and unpinned actions. |
| Dependency review | On pull requests, fails if the change adds a dependency with a high or critical advisory. |

**`docker-ci.yaml`** runs on pushes that change Go files, `go.mod`, `go.sum`,
`ui/` or the `Dockerfile`, and can be started by hand.

| Job | What it does |
|---|---|
| Checks | Runs `ci.yaml`. |
| Build amd64, Build arm64 | Build the image for each platform once the checks pass. On `main`, push it to `ghcr.io/m-adawi/swarm-cd` by digest. |
| Semantic Release | On `main`, create a GitHub release with [semantic-release](https://semantic-release.gitbook.io/), based on the commit messages since the last release. |
| Push Multi-arch Manifest | When a release is created, tag the images `latest` and `<version>`. |

All actions are pinned to a commit SHA. Dependabot updates them, along with the
Go, npm and Docker dependencies, every week.
