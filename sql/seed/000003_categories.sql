BEGIN;

-- Seed the product category hierarchy. This can be run repeatedly.
INSERT INTO categories (name, parent_id)
VALUES
    ('Books', NULL),
    ('Clothes', NULL),
    ('Technology', NULL)
ON CONFLICT DO NOTHING;

INSERT INTO categories (name, parent_id)
SELECT child.name, parent_category.id
FROM (
    VALUES
        ('Books', 'Fiction'),
        ('Books', 'Non-fiction'),
        ('Books', 'Children''s'),
        ('Clothes', 'Tops'),
        ('Clothes', 'Bottoms'),
        ('Clothes', 'Accessories'),
        ('Technology', 'Phones'),
        ('Technology', 'Tablets'),
        ('Technology', 'Chargers')
) AS child(parent_name, name)
JOIN categories AS parent_category
    ON parent_category.name = child.parent_name
   AND parent_category.parent_id IS NULL
ON CONFLICT DO NOTHING;

COMMIT;
