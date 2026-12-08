# e-com project
-project that reflects my understanding of business logic and web design
-using stack : Go, HTMX, Postgres, HTML/CSS
-all readables and designs decision will be in docs

## Database configuration

Copy `.env.example` to `.env` and replace the PostgreSQL placeholders with your local database credentials. The application loads `.env` at startup; explicitly exported environment variables take priority. The `.env` file is ignored by Git.

The initial database schema is in [`migration/000001_initial_schema.up.sql`](migration/000001_initial_schema.up.sql).

## Authentication

After applying the schema and role seed, apply `sql/seed/000002_admin.sql` to create the development administrator account. The application reads the PostgreSQL settings from the environment (or `DATABASE_URL`), verifies active users with bcrypt, and stores only a SHA-256 hash of each session token in the `sessions` table.

The development seed account is `admin@luma.local`. Its password is provided separately for local development and should be changed before any shared or production use.
