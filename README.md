# e-com project
-project that reflects my understanding of business logic and web design
-using stack : Go, HTMX, Postgres, HTML/CSS
-all readables and designs decision will be in docs

## Database configuration

Copy `.env.example` to `.env` and replace the PostgreSQL placeholders with your local database credentials. The `.env` file is ignored by Git.

The initial database schema is in [`migration/000001_initial_schema.up.sql`](migration/000001_initial_schema.up.sql).
