-- Audit Trail > Riwayat Open Page: one row per page a user opens
-- (backend/internal/pagelog). Like user_login_logs, user_id has no foreign key
-- so the log outlives the account. menu and sub_menu are the titles at that
-- moment, so renaming a menu does not change the history.
CREATE TABLE IF NOT EXISTS user_page_logs (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id   UUID NOT NULL,
    path      TEXT NOT NULL,
    menu      TEXT NOT NULL,
    sub_menu  TEXT NOT NULL DEFAULT '', -- empty for a top-level page such as Home
    opened_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS user_page_logs_opened_at_idx ON user_page_logs (opened_at);

INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT p.id, 'Riwayat Open Page', 'circle', '/audit-trail/riwayat-open-page', 20
FROM menus p
WHERE p.title = 'Audit Trail' AND p.parent_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM menus m WHERE m.path = '/audit-trail/riwayat-open-page');
