# SwarmCD UI

This directory contains the SwarmCD UI, a web-based user interface for checking
the deployment status of the stacks. The UI is built using React and bundled by
Vite. In production, SwarmCD serves it at `/ui`.

For the layout of this directory and the full list of npm scripts, see the
[source tree reference](../docs/reference/source-tree.md).

## Install the dependencies

1. Install [Node.js](https://nodejs.org/en/download/package-manager) 22.
2. From this directory, install the dependencies:

   ```bash
   npm install
   ```

## Run the development server

```bash
npm run dev
```

The development server sends API calls (`/stacks`, `/me`, `/login`, `/logout`)
to a SwarmCD running on `localhost:8080`, so start one first, as described in
[contributing](../docs/how-to/contribute.md). Log in with one of its users.

## Run the tests

```bash
npm test
```

To see test coverage:

```bash
npm run coverage
```

## Lint the code

```bash
npm run lint
```

Any ESLint warning makes the command fail. The configuration is in
`eslint.config.js`.

## Format the code

```bash
npm run format
```

CI runs `npm run format:check` and fails if a file isn't formatted with
Prettier.

## Build for production

```bash
npm run build
```

The build lints the code first, then writes the production build to the `dist`
directory. To serve the build locally:

```bash
npm run preview
```

## Set up your editor

In VS Code, install the extensions that `.vscode/extensions.json` recommends,
then use these settings in `.vscode/settings.json`:

```json
{
  "editor.codeActionsOnSave": {
    "source.organizeImports": "always",
    "source.fixAll.eslint": "always"
  },
  "editor.tabSize": 2,
  "editor.formatOnSave": true,
  "eslint.format.enable": true,
  "eslint.lintTask.enable": true,
  "editor.defaultFormatter": "esbenp.prettier-vscode"
}
```
