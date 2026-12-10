# E-com project diary

This project reflects my understanding of business logic and web design.

Stack: Go, HTMX, PostgreSQL, HTML, and CSS.

Design decisions and other readable documentation live in `docs/`.

## Database configuration

Copy `.env.example` to `.env` and replace the PostgreSQL placeholders with your local database credentials. The application loads `.env` at startup; explicitly exported environment variables take priority. The `.env` file is ignored by Git.

The initial database schema is in [`sql/migration/001_initial_schema.sql`](sql/migration/001_initial_schema.sql).

## Authentication

After applying the schema and role seed, apply `sql/seed/000002_admin.sql` to create the development administrator account. The application reads the PostgreSQL settings from the environment (or `DATABASE_URL`), verifies active users with bcrypt, and stores only a SHA-256 hash of each session token in the `sessions` table.

The development seed account is `admin@luma.local`. Its password is provided separately for local development and should be changed before any shared or production use.

## Work log

### 2026-12-10 08:49 +07 — Work log

- Made the HTTP server use an explicit `http.ServeMux`.
- Corrected the database migration path in the project documentation.
- Renamed this document from `README.md` to `diary.md` so it can track project work and changes.

### 2026-12-10 08:49 +07 — Current project state

- Built a barely functional storefront with a landing page and login page.
- Added authentication backed by the `users` and `sessions` tables.
- The `users` table currently contains one seeded administrator account.
- Product cards are currently backed by in-memory catalog data for the landing page.

### 2026-12-10 08:49 +07 — Planned next step

- Build an administrator page where the admin can add products and persist them to the product catalog tables, including `categories`, `products`, `product_variants`, and related product data.
- The admin product form should support an image, product name, and description.
- The catalog will have three top-level categories, each with three child categories. There is no separate `subcategories` table; the existing `categories` table models this hierarchy through `parent_id`.

### 2026-12-10 08:49 +07 — Category seed plan

- Books: Fiction, Non-fiction, Children’s.
- Clothes: Tops, Bottoms, Accessories.
- Technology: Phones, Tablets, Chargers.
- Added `sql/seed/000003_categories.sql` to seed this hierarchy idempotently.
- Added explicit connection-pool limits and a five-second startup database ping timeout.
