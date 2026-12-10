# Repository Guidelines

## Project Structure

This repository is an early-stage e-commerce project using Go, PostgreSQL, and HTMX.

- `sql/migration/` contains versioned PostgreSQL migrations, beginning with `001_initial_schema.sql`.
- `docs/` contains the ERD, schema draft, and design documentation.
- `static/js/` contains browser-side JavaScript assets.
- `diary.md` documents the current project setup and tracks project changes.
- `.env` and `.env.example` hold local database configuration; never commit secrets.

Application source and tests have not been added yet. Place future Go packages in clearly named directories and keep tests alongside the package they cover.

## Development and Database Commands

Load local configuration before database commands:

```bash
set -a; . ./.env; set +a
```

Apply the initial schema:

```bash
PGPASSWORD="$DB_PASSWORD" PGSSLMODE="$DB_SSLMODE" \
psql -v ON_ERROR_STOP=1 -h "$DB_HOST" -p "$DB_PORT" \
  -U "$DB_USER" -d "$DB_NAME" -f migration/000001_initial_schema.up.sql
```

Check PostgreSQL readiness with `pg_isready -h "$DB_HOST" -p "$DB_PORT" -d "$DB_NAME" -U "$DB_USER"`. No application build, test, or lint command is configured yet; use `go build ./...`, `go test ./...`, and `gofmt` when Go source is introduced.

## Coding and Naming Conventions

Format Go code with `gofmt`. Follow idiomatic Go naming: exported identifiers use `PascalCase`, internal identifiers use `camelCase`, and package names are short and lowercase. Use lowercase, descriptive SQL migration names with an ordered numeric prefix; add new schema changes as new migrations rather than editing applied migrations.

## Testing Guidelines

Use Go’s standard `testing` package, with files named `*_test.go` and test functions named `TestThing`. Add database integration tests only when they can use an explicitly configured test database; do not use production credentials.

## Commits and Pull Requests

Existing commits are brief but do not establish a formal convention. Use imperative, specific subjects such as `add product repository`. Pull requests should explain the change, identify migration or configuration impact, describe verification commands, and include screenshots for UI changes.

## Security and Configuration

Keep secrets in ignored `.env` files. Update `.env.example` with placeholder keys when configuration changes, and never commit passwords, tokens, or production connection strings.
