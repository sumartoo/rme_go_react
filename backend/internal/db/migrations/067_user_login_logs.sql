-- Audit Trail > Riwayat Login: one row per successful login
-- (backend/internal/loginlog). user_id has no foreign key on purpose: the log
-- must outlive the account it is about.
CREATE TABLE IF NOT EXISTS user_login_logs (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id  UUID NOT NULL,
    login_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS user_login_logs_login_at_idx ON user_login_logs (login_at);

-- Only Superadmin (all_access) sees the new group; give it to other roles in
-- Management > Role. They then see only the logins of users of their branches.
INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT NULL, 'Audit Trail', 'history', NULL, 125
WHERE NOT EXISTS (SELECT 1 FROM menus WHERE title = 'Audit Trail' AND parent_id IS NULL);

INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT p.id, 'Riwayat Login', 'circle', '/audit-trail/riwayat-login', 10
FROM menus p
WHERE p.title = 'Audit Trail' AND p.parent_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM menus m WHERE m.path = '/audit-trail/riwayat-login');
