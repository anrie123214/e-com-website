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
- Built an admin-only `/admin` workspace with category browsing and transactional product creation for products, images, and variants.
- Restricted product assignment to child categories; top-level categories are used only as parent collections.
- Changed `/admin` into a dashboard with three options: see sales, see inventory, and add an item. Product entry now lives at `/admin/products/new`.
- Product slugs are now generated automatically from the product name, and product names reject special characters.
- Consolidated the admin views into one shared HTML shell with a navbar and HTMX swaps for the dashboard, product form, sales, and inventory views.
- Added sticky admin navigation and HTMX back-to-dashboard buttons on the product, sales, and inventory views.
- Updated the admin navigation to hide while scrolling down and reappear while scrolling up.
- Product entry now requires selecting a top-level category first; HTMX then loads its child categories into the subcategory field, and the server rejects parent categories as product assignments.
- Tidied product input handling so failed submissions return to the HTMX form with the entered values preserved and an inline validation message.
- Added SKU validation: only uppercase letters, numbers, and hyphens are accepted, with invalid input shown in red.

### 2026-12-10 14:58 +07 — Next session plan

Tomorrow we will work out how product image storage should work before adding more admin features:

- Decide between local filesystem storage for the demo and an object-storage service for a later deployment.
- Decide whether the admin form should accept uploaded files, image URLs, or both.
- Keep image metadata in `product_images`, including the stored path or URL and alt text.
- Add file type, file size, naming, and access validation before accepting uploads.
- Connect stored images to the admin product form and the storefront product grid.

### 2026-12-10 15:11 +07 — Interface polish

- Refreshed the color palette toward warm ivory, deep forest, muted sage, clay, and restrained terracotta accents.
- Made the Save product button disabled and grey until all required product fields are valid.
- Changed validation warnings and invalid input boxes to a bright red warning style.
- Stabilized the SKU and price row by reserving validation-message space and aligning both fields consistently.
