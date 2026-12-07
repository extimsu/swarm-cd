# Security policy

## Supported versions

Security fixes go into the latest release only. Upgrade to the newest
`ghcr.io/m-adawi/swarm-cd` image to receive them.

## Report a vulnerability

Do not open a public issue for a security problem.

Report it privately through
[GitHub's private vulnerability reporting](../../security/advisories/new)
(the **Report a vulnerability** button on the repository's **Security** tab).
Include:

- the SwarmCD version or image digest
- what an attacker can do, and what access they need first
- steps or a configuration that reproduces it

You'll get an answer in the advisory thread. Once a fix is released, the
advisory is published and you're credited unless you ask not to be.

## Scope

SwarmCD runs with access to the Docker socket of a Swarm manager and deploys
whatever the configured repositories contain. Anyone who can push to those
repositories can already run any service on the swarm, so that is not treated as
a vulnerability. The [security explanation](docs/explanation/security.md)
describes this trust model.

In scope are, for example: a way to make SwarmCD deploy something that isn't in
a configured repository, leaking repository credentials or decrypted secrets,
and vulnerabilities in the HTTP API or the web UI.

## Automated checks

Every pull request runs golangci-lint (including gosec) and these security
scans: CodeQL, govulncheck, npm audit, Trivy (container image, secrets and
Dockerfile), a workflow audit with zizmor, and GitHub's dependency review. The
scans also run weekly on `main`. Dependabot keeps Go, npm, Docker and GitHub
Actions dependencies up to date. Accepted findings are listed with their reason
in [`.trivyignore`](.trivyignore).
