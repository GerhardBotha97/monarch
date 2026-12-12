# Contributing to Monarch

Thanks for taking the time to contribute. Monarch is a public preview; small, focused changes with
clear tests are the easiest to review.

## Prerequisites

- Docker with Compose v2
- Go **1.27.5+** for gateway work
- Node **24.18.0** and npm for web work (see `.nvmrc`)
- `golangci-lint` for Go linting

## Local setup

```bash
git clone https://github.com/GerhardBotha97/monarch.git
cd monarch
make init          # creates .env from .env.example
# edit .env and replace the development secrets
make up            # build and start the stack
```

Open <http://localhost:8088>. The bootstrap administrator is created only when the users table is
empty; use the credentials in `.env` and change the password immediately.

Host development:

```bash
make dev-db
make migrate
make run-api       # gateway
make run-worker
make run-web       # Vite
```

The optional lab profile is separate and requires Docker socket access, large images and an OpenCode
API key:

```bash
make lab-up
```

See the README lab section for details. Do not enable the lab profile on a shared host.

## Tests and checks

Run the relevant checks before opening a pull request:

```bash
make test          # Go tests + web typecheck/tests/build
make lint          # Go vet/lint + web typecheck
make smoke         # API/auth/security smoke tests; stack must be running
make test-e2e      # Playwright; stack must be running
```

When changing the API contract:

```bash
cd apps/web && npm run generate:api
```

Commit the regenerated `apps/web/src/lib/api/schema.d.ts`.

When adding a database change, add a new Goose migration under `database/migrations/`. Never edit a
migration that has already been applied.

## Pull requests

- Keep changes focused and describe the behavior change.
- Include tests for new behavior and note any checks you could not run.
- Update the README or docs when setup, behavior or limitations change.
- Do not commit `.env`, API keys, database dumps, generated test screenshots or customer data.
- Link the issue being fixed, if one exists.
- CI must pass before merge.

## Commit style

Use clear imperative subjects, for example:

```text
Add Artex lab promotion
Fix lab sandbox cleanup on cancel
Pin Node 24.18.0
```

Group unrelated changes into separate commits when practical.

## Security

Do not report security vulnerabilities in a public issue. Follow [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contributions are licensed under the repository's
[MIT License](LICENSE).
