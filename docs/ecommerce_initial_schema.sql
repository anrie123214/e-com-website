-- E-commerce Backend: initial PostgreSQL schema
-- Draft v1 | PostgreSQL 14+
-- Run against an empty database. This is a bootstrap script; later changes
-- should be introduced through new, versioned migrations rather than editing this file.

BEGIN;

-- 1. Identity and access
CREATE TABLE roles (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(50) NOT NULL UNIQUE,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_id       BIGINT NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    email         VARCHAR(255) NOT NULL,
    password_hash TEXT NOT NULL,
    full_name     VARCHAR(150) NOT NULL,
    phone         VARCHAR(30),
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_users_email_lower ON users (LOWER(email));

CREATE TABLE user_addresses (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label         VARCHAR(50),
    recipient_name VARCHAR(150) NOT NULL,
    phone         VARCHAR(30) NOT NULL,
    address_line1 VARCHAR(255) NOT NULL,
    address_line2 VARCHAR(255),
    ward          VARCHAR(100),
    district      VARCHAR(100),
    city          VARCHAR(100) NOT NULL,
    province      VARCHAR(100),
    postal_code   VARCHAR(20),
    country_code  CHAR(2) NOT NULL DEFAULT 'VN',
    is_default    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_user_addresses_one_default
    ON user_addresses(user_id) WHERE is_default = TRUE;

CREATE TABLE refresh_tokens (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Product catalog
CREATE TABLE categories (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       VARCHAR(100) NOT NULL,
    parent_id  BIGINT REFERENCES categories(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_categories_not_own_parent CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE UNIQUE INDEX uq_categories_root_name
    ON categories (LOWER(name)) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX uq_categories_child_name
    ON categories (parent_id, LOWER(name)) WHERE parent_id IS NOT NULL;

CREATE TABLE products (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id  BIGINT NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    name         VARCHAR(200) NOT NULL,
    slug         VARCHAR(220) NOT NULL UNIQUE,
    description  TEXT,
    brand        VARCHAR(100),
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE product_images (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    image_url   TEXT NOT NULL,
    alt_text    VARCHAR(255),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_primary  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_product_images_sort_order CHECK (sort_order >= 0)
);

CREATE UNIQUE INDEX uq_product_images_one_primary
    ON product_images(product_id) WHERE is_primary = TRUE;

CREATE TABLE product_variants (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  BIGINT NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    sku         VARCHAR(100) NOT NULL UNIQUE,
    attributes  JSONB NOT NULL DEFAULT '{}'::JSONB,
    price       NUMERIC(14,2) NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_product_variants_price CHECK (price >= 0),
    CONSTRAINT ck_product_variants_attributes_object CHECK (JSONB_TYPEOF(attributes) = 'object')
);

-- 3. Cart and inventory
CREATE TABLE carts (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status      VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_carts_status CHECK (status IN ('ACTIVE', 'CONVERTED', 'ABANDONED'))
);
-- Multiple active carts per user are allowed in this version.

CREATE TABLE cart_items (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    cart_id     BIGINT NOT NULL REFERENCES carts(id) ON DELETE CASCADE,
    variant_id  BIGINT NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity    INTEGER NOT NULL,
    added_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_cart_items_cart_variant UNIQUE (cart_id, variant_id),
    CONSTRAINT ck_cart_items_quantity CHECK (quantity > 0)
);

CREATE TABLE inventories (
    variant_id        BIGINT PRIMARY KEY REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity_on_hand  INTEGER NOT NULL DEFAULT 0,
    reserved_quantity INTEGER NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_inventory_nonnegative CHECK (
        quantity_on_hand >= 0 AND reserved_quantity >= 0
        AND reserved_quantity <= quantity_on_hand
    )
);

CREATE TABLE orders (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    order_number     VARCHAR(40) NOT NULL UNIQUE,
    status           VARCHAR(30) NOT NULL DEFAULT 'PENDING_PAYMENT',
    currency_code    CHAR(3) NOT NULL DEFAULT 'VND',
    subtotal         NUMERIC(14,2) NOT NULL,
    discount_total   NUMERIC(14,2) NOT NULL DEFAULT 0,
    shipping_fee     NUMERIC(14,2) NOT NULL DEFAULT 0,
    tax_total        NUMERIC(14,2) NOT NULL DEFAULT 0,
    grand_total      NUMERIC(14,2) NOT NULL,
    shipping_address JSONB NOT NULL,
    placed_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_orders_status CHECK (status IN (
        'PENDING_PAYMENT', 'PAID', 'PROCESSING', 'SHIPPED',
        'DELIVERED', 'CANCELLED', 'EXPIRED', 'REFUNDED'
    )),
    CONSTRAINT ck_orders_amounts_nonnegative CHECK (
        subtotal >= 0 AND discount_total >= 0 AND shipping_fee >= 0
        AND tax_total >= 0 AND grand_total >= 0
    ),
    CONSTRAINT ck_orders_shipping_address_object CHECK (JSONB_TYPEOF(shipping_address) = 'object')
);

CREATE TABLE order_items (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id            BIGINT NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    variant_id          BIGINT NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    product_name        VARCHAR(200) NOT NULL,
    sku                 VARCHAR(100) NOT NULL,
    variant_attributes  JSONB NOT NULL DEFAULT '{}'::JSONB,
    unit_price          NUMERIC(14,2) NOT NULL,
    quantity            INTEGER NOT NULL,
    subtotal            NUMERIC(14,2) NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_order_items_unit_price CHECK (unit_price >= 0),
    CONSTRAINT ck_order_items_quantity CHECK (quantity > 0),
    CONSTRAINT ck_order_items_subtotal CHECK (subtotal >= 0),
    CONSTRAINT ck_order_items_attributes_object CHECK (JSONB_TYPEOF(variant_attributes) = 'object')
);

CREATE TABLE stock_movements (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    variant_id     BIGINT NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    order_item_id  BIGINT REFERENCES order_items(id) ON DELETE RESTRICT,
    movement_type  VARCHAR(20) NOT NULL,
    quantity       INTEGER NOT NULL,
    note           TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_stock_movements_type CHECK (
        movement_type IN ('RESTOCK', 'RESERVE', 'RELEASE', 'SALE', 'ADJUSTMENT', 'RETURN')
    ),
    CONSTRAINT ck_stock_movements_quantity CHECK (quantity > 0)
);

CREATE TABLE order_status_history (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    old_status  VARCHAR(30),
    new_status  VARCHAR(30) NOT NULL,
    note        TEXT,
    changed_by  BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Payments
CREATE TABLE payments (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    BIGINT NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    provider    VARCHAR(50) NOT NULL,
    status      VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    amount      NUMERIC(14,2) NOT NULL,
    currency_code CHAR(3) NOT NULL DEFAULT 'VND',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_payments_status CHECK (
        status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'CANCELLED', 'REFUNDED', 'PARTIALLY_REFUNDED')
    ),
    CONSTRAINT ck_payments_amount CHECK (amount >= 0)
);

CREATE TABLE payment_transactions (
    id                      BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    payment_id              BIGINT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    transaction_type        VARCHAR(20) NOT NULL,
    status                  VARCHAR(20) NOT NULL,
    provider_transaction_id VARCHAR(150),
    amount                  NUMERIC(14,2) NOT NULL,
    response_payload        JSONB,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_payment_transactions_type CHECK (
        transaction_type IN ('AUTHORIZE', 'CAPTURE', 'REFUND', 'VOID')
    ),
    CONSTRAINT ck_payment_transactions_status CHECK (
        status IN ('PENDING', 'SUCCEEDED', 'FAILED')
    ),
    CONSTRAINT ck_payment_transactions_amount CHECK (amount >= 0)
);

-- 5. Supporting indexes
CREATE INDEX idx_users_role_id ON users(role_id);
CREATE INDEX idx_user_addresses_user_id ON user_addresses(user_id);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_categories_parent_id ON categories(parent_id);
CREATE INDEX idx_products_category_id ON products(category_id);
CREATE INDEX idx_product_images_product_id ON product_images(product_id);
CREATE INDEX idx_product_variants_product_id ON product_variants(product_id);
CREATE INDEX idx_carts_user_status ON carts(user_id, status);
CREATE INDEX idx_cart_items_variant_id ON cart_items(variant_id);
CREATE INDEX idx_stock_movements_variant_created ON stock_movements(variant_id, created_at DESC);
CREATE INDEX idx_stock_movements_order_item_id ON stock_movements(order_item_id);
CREATE INDEX idx_orders_user_placed ON orders(user_id, placed_at DESC);
CREATE INDEX idx_orders_status ON orders(status);
CREATE INDEX idx_order_items_order_id ON order_items(order_id);
CREATE INDEX idx_order_items_variant_id ON order_items(variant_id);
CREATE INDEX idx_order_status_history_order_created ON order_status_history(order_id, created_at DESC);
CREATE INDEX idx_payments_order_id ON payments(order_id);
CREATE INDEX idx_payment_transactions_payment_id ON payment_transactions(payment_id);
CREATE UNIQUE INDEX uq_payment_transactions_provider_txn
    ON payment_transactions(provider_transaction_id)
    WHERE provider_transaction_id IS NOT NULL;

COMMIT;

-- Seed data is intentionally kept separate from this schema script.
-- Suggested next step: seed roles and the 12 initial categories.
