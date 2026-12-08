# Database Domains

The initial database migration is organized into the following business domains.

Migration source: [`sql/migration/001_initial_schema.sql`](../sql/migration/001_initial_schema.sql)

## 1. Authentication & Authorization

| Table | Purpose | Origin |
| --- | --- | --- |
| `users` | Customer, staff, and admin accounts | Original |
| `roles` | Defines account roles | Original |
| `permissions` | Defines individual permissions | Added |
| `user_roles` | Assigns multiple roles to users | Added |
| `role_permissions` | Assigns permissions to roles | Added |
| `sessions` | Server-side login sessions | Replaces original `refresh_tokens` |
| `user_auth_tokens` | Email verification and password reset | Added |

## 2. Customer Management

| Table | Purpose | Origin |
| --- | --- | --- |
| `user_addresses` | Customer's saved addresses | Original |

## 3. Product Catalog

| Table | Purpose | Origin |
| --- | --- | --- |
| `categories` | Product categories and subcategories | Original |
| `products` | Product information | Original |
| `product_images` | Product image paths and metadata | Original |
| `product_variants` | SKU, attributes, and variant pricing | Original |

## 4. Inventory Management

| Table | Purpose | Origin |
| --- | --- | --- |
| `inventories` | On-hand and reserved stock per variant | Original |
| `stock_movements` | Stock adjustments, reservations, sales, and returns | Original |

## 5. Shopping Cart

| Table | Purpose | Origin |
| --- | --- | --- |
| `carts` | Customer shopping carts | Original |
| `cart_items` | Products and quantities in carts | Original |

## 6. Order Management

| Table | Purpose | Origin |
| --- | --- | --- |
| `orders` | Main order information and totals | Original |
| `order_items` | Purchased product and variant snapshots | Original |
| `order_status_history` | Tracks order status changes | Original |

## 7. Payment Management

| Table | Purpose | Origin |
| --- | --- | --- |
| `payments` | Payment records associated with orders | Original |
| `payment_transactions` | Gateway payment attempts and responses | Original |

## Migration Notes

- Users can have multiple roles through `user_roles`; `users` no longer stores a single `role_id`.
- Permissions are assigned to roles through `role_permissions`.
- `sessions` stores server-side session records and replaces the original `refresh_tokens` table.
- `user_auth_tokens` supports one-time email verification and password reset flows.
