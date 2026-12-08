BEGIN;

-- Development admin account. The password is not stored in plaintext.
-- Email: admin@luma.local
WITH inserted_user AS (
    INSERT INTO users (email, password_hash, full_name)
    VALUES (
        'admin@luma.local',
        '$2a$10$V.3IH3l3ImqYEJDMrx5TCekJOiIlXInICppFQTkZFm0ETOa2YGo3y',
        'Luma Administrator'
    )
    ON CONFLICT DO NOTHING
    RETURNING id
), admin_user AS (
    SELECT id FROM inserted_user
    UNION ALL
    SELECT id FROM users WHERE LOWER(email) = 'admin@luma.local'
), admin_role AS (
    SELECT id FROM roles WHERE name = 'ADMIN'
)
INSERT INTO user_roles (user_id, role_id)
SELECT admin_user.id, admin_role.id
FROM admin_user CROSS JOIN admin_role
ON CONFLICT DO NOTHING;

COMMIT;
