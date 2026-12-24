-- Add three R2 storage metadata columns for product images.
-- Existing image rows remain valid because these columns are nullable.

BEGIN;

ALTER TABLE product_images
    ADD COLUMN object_key TEXT,
    ADD COLUMN content_type VARCHAR(100),
    ADD COLUMN file_size_bytes BIGINT,
    ADD CONSTRAINT ck_product_images_file_size_nonnegative
        CHECK (file_size_bytes IS NULL OR file_size_bytes >= 0);

CREATE UNIQUE INDEX uq_product_images_object_key
    ON product_images(object_key)
    WHERE object_key IS NOT NULL;

COMMIT;
