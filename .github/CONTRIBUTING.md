# Contributing to SwarmCD

Thanks for helping. Bug reports, fixes, features and documentation are all welcome.

- **Questions and bugs:** open an issue. For security
  problems, follow the [security policy](../SECURITY.md) instead.
- **Larger changes:** open an issue first to agree on the approach, so your work
  doesn't go to waste.

## Make a change

1. Fork the repo and create a branch from `main`.
2. Set up the tools and run the tests as described in
   [Contribute to SwarmCD](../docs/how-to/contribute.md).
3. Add or update tests for what you change. Update the docs in `docs/` if
   behaviour or configuration changes.
4. Run the same checks as CI before you push (see
   [Run the checks](../docs/how-to/contribute.md#run-the-checks)).
5. Open a pull request and fill in the template.

## Commit messages

Releases and their changelogs are generated from the commit messages on `main`,
so use [Conventional Commits](https://www.conventionalcommits.org/):

- `fix: …` releases a patch version
- `feat: …` releases a minor version
- `docs: …`, `test: …`, `ci: …`, `refactor: …`, `build: …` don't release

A `BREAKING CHANGE:` footer releases a major version.

## Licence

By contributing, you agree that your contributions are licensed under the
[GPL-3.0](../LICENSE), the project's licence.
