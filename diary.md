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

### 2026-12-10 15:11 +07 — Interface polish

- Refreshed the color palette toward warm ivory, deep forest, muted sage, clay, and restrained terracotta accents.
- Made the Save product button disabled and grey until all required product fields are valid.
- Changed validation warnings and invalid input boxes to a bright red warning style.
- Stabilized the SKU and price row by reserving validation-message space and aligning both fields consistently.
- Added explanatory comments throughout `pages.go` for the account, admin, HTMX, category, product, validation, and slug logic.

### 2026-12-10 15:22 +07 — Next implementation plan

- Finish the Add an item feature.
- Decide where product photos will be stored for the demo and later deployment.
- Determine whether image storage changes the database design, especially the `product_images` fields and stored path or URL.

### 2026-12-22 — R2 catalog and inventory

- Added `sql/migration/002_add_three_columns_to_product_images.sql` with R2 object keys, processed content types, and processed file sizes for product images.
- Configured the Go application to use Cloudflare R2 through its S3-compatible API and the `files/` object prefix in the `e-com-project` bucket.
- Finished the Add an item feature with multipart image uploads, image validation, square cropping, resizing to a maximum of 1200×1200 without upscaling, and JPEG conversion before upload.
- Connected uploaded product images to PostgreSQL metadata and the storefront’s database-backed catalog.
- Added product description protection at the website and server layers with a 500-character maximum.
- Fixed HTMX form validation binding so the Save product button works when the form is loaded dynamically.
- Added safe product removal from inventory: products are deactivated, variants are deactivated, image metadata is removed, and associated R2 objects are deleted.
- Added image processing, template parsing, and application tests; `go test ./...` passes.

### 2026-12-23 — Diary update preference

- Update this diary only when explicitly requested.

### 2026-12-23 — Product and inventory database interaction

- Product creation now inserts the product, variant, image metadata, and inventory record in one transaction, including on-hand and reserved quantities.
- Product removal now deletes unreferenced product records and their dependent inventory, cart, variant, image metadata, and R2 objects.
- Products referenced by order or stock history are archived instead of deleted so historical records remain valid.

### 2026-12-24 — Inventory improvements and admin restructure

- Added category filtering and debounced inventory search across product names, descriptions, SKUs, and category names.
- Added editable on-hand and reserved quantity fields with server-side validation and one transactional Save changes action.
- Prevented invalid inventory updates, including negative quantities and reserved stock greater than on-hand stock.
- Restructured the admin feature into the `internal/admin` package with separate dashboard, inventory, products, and sales handlers.
- Added a small R2 adapter between the main application and the admin package, and renamed the Go module to `e-com-website`.

### 2026-12-29 — Product pages and cart

- Removed the in-memory demo products so the storefront now uses only active database products and real category filters.
- Added database-backed product detail pages at `/products/{slug}` with product metadata, creation date, stock information, and all product images.
- Added a product image slider with thumbnails and previous/next controls.
- Added authenticated Add to cart functionality using the existing `carts` and `cart_items` tables, including stock validation and quantity merging.
- Added a cart page with item totals and item removal.
- Added login return handling so customers return to the product page after signing in.
- Fixed product and cart layout issues, including image sizing, thumbnail alignment, purchase controls, and cart-row spacing.
- Added template coverage for the new product and cart pages; `go test ./...` passes.

### 2026-12-29 — Authentication and checkout progress

- Added a demo forgot-password flow with HTMX panel swaps, one-time hashed reset tokens, 30-minute expiry, password validation, and session revocation after a successful reset.
- Organized the password-reset handler under `internal/auth`.
- Updated cart language and presentation from “bag” to “cart,” including compact quantity markers such as `×2` beside cart totals.
- Started the checkout experience with a cart order summary and checkout entry point; shipping, payment, and order submission are still incomplete.
- Next: add customer address collection and persistence through the account or checkout flow using `user_addresses`, rather than the login form.

### 2026-12-29 — Checkout, demo payments and admin sales

- Added cart links to the storefront and account page, plus a Cart → Shipping → Payment progress indicator. Customers can save and edit their default shipping address in `user_addresses`.
- Added cash on delivery and a demo card form with live Visa, Mastercard and American Express detection. Card details stay in the browser. Demo card orders are recorded as paid without charging a card, and cash orders remain pending until collection.
- Order placement now saves the order, item prices, shipping address, payment and stock movements in one transaction. It deducts unreserved stock, clears the cart and shows an order confirmation. Duplicate submissions return the same receipt, and stock shortages roll back the entire checkout.
- Restricted admin accounts to browsing and store management. Cart and checkout routes now enforce that restriction on the server.
- Built the read-only sales report at `/admin/sales` with search, date, status and payment filters, pagination and expandable order details. It separates demo card sales from cash due on delivery and excludes cancelled, expired and refunded orders from monetary totals.
- Verified the Go build, PostgreSQL integration tests and browser flows on desktop and mobile. No schema migration was needed. Set `TEST_DATABASE_URL` to a separate test database to run the integration tests.
