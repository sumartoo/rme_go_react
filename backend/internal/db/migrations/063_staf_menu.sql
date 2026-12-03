-- "Staf": Owners and Admins manage the staff of their own branches
-- (backend/internal/staff). A caller only sees users mapped to one of their
-- branches, and only gives roles below their own level (roles.level, 062).
INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT NULL, 'Staf', 'users', '/staf', 115
WHERE NOT EXISTS (SELECT 1 FROM menus WHERE path = '/staf');

INSERT INTO role_menus (role_id, menu_id)
SELECT r.id, m.id
FROM roles r
JOIN menus m ON m.path = '/staf'
WHERE r.name IN ('Owner', 'Admin')
ON CONFLICT DO NOTHING;
