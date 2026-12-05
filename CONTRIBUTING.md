# Contributing to GoEasyERP

Thank you for your interest in GoEasyERP. There are many ways to help, and code is only one of them.

## Ways to help

- **Try it and report what goes wrong.** Install it with the one-line command in the [README](README.md), or use the [live demo](https://goeasyerp.org/demo/), and open an [issue](https://github.com/hansjlachmann/goeasyerp/issues/new/choose) for anything that breaks.
- **Ask and answer questions** in [Discussions](https://github.com/hansjlachmann/goeasyerp/discussions).
- **Improve the documentation** in `docs/` and on [goeasyerp.org/docs](https://goeasyerp.org/docs/).
- **Translate.** The interface is in English, Danish and Norwegian (`translations/en-US`, `da-DK`, `nb-NO`). A new language is a welcome contribution.
- **Write code.** The issues labelled [good first issue](https://github.com/hansjlachmann/goeasyerp/labels/good%20first%20issue) are small and well described.

## Before you start

For anything larger than a small fix, open an issue or a discussion first, so that we agree on the approach before you spend time on it.

New functionality that only some installations need belongs in an extension app, not in the base application. [EXTENSIONS.md](EXTENSIONS.md) explains how an app adds tables, pages and business logic without changing the base.

## Development setup

You need Go (the version in `go.mod`), Node.js 22 and, for the full stack, Docker.

```bash
# API server, from the project root (asks for a SQLite database file and a company)
go run ./cmd/api-server

# Frontend, in a second terminal
cd frontend && npm install && npm run dev
```

Tables, pages and menus are defined in YAML in `backend/definitions/`. After changing a table definition, regenerate the code and commit it with your change:

```bash
go generate ./backend/generated/tables
```

Never edit files in `backend/generated/` by hand: they are overwritten.

## Checks before a pull request

CI runs these, and a pull request must pass them:

```bash
golangci-lint run --timeout=10m   # version 2.15.0, as in CI
go build ./...
go test ./...

cd frontend
npm ci
npm run check
npm run test:coverage
npm run build
```

CI also runs `go generate ./backend/generated/tables` and fails when the generated code in the pull request is not up to date.

The Go tests need no database server: they use SQLite. Tests that also check PostgreSQL run only when `TEST_POSTGRES_DSN` is set, as in CI. To run them, start the database of `docker-compose.yml`, create a test database and point the tests at it:

```bash
docker compose up -d db
docker compose exec db createdb -U openerp go_test
TEST_POSTGRES_DSN='postgres://openerp:openerp@localhost:5432/go_test?sslmode=disable' go test ./...
```

## Pull requests

- Keep a pull request to one topic, and keep it small where you can.
- Describe what it changes and why, and add a screenshot for changes to the interface.
- Every function must work from the keyboard, without a mouse.
- New interface texts need an entry in all three languages. Write the English text, and leave the Danish and Norwegian entries for a reviewer if you don't speak them.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/): `feat: …`, `fix: …`, `docs: …`. The release notes are made from them.

## Original work only

GoEasyERP is published under the [MIT licence](LICENSE), and by submitting a contribution you agree that it is published under the same licence.

Submit only work that you wrote yourself, or that is published under a licence compatible with MIT, and say where it comes from. Do not copy code, table and field designs, texts or data from proprietary business software, even if you have access to it through your work.

## Security

Do not report security problems in public issues. Follow [SECURITY.md](SECURITY.md).

## Contact

Write to [contact@goeasyerp.org](mailto:contact@goeasyerp.org). ERP Development AS, which develops GoEasyERP, also offers consulting for installation, setup and extension apps.
