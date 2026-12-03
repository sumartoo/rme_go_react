-- "Admin Klinik": the role a new client gets when they sign up at /register.
-- It sees every top-level menu except Management (User, Role, Cabang), so a
-- client cannot map themselves to other clients' branches or change roles.
-- Their data access is limited to the branch created at sign-up (refbranchauth).
-- Top-level menus added later are not granted automatically.
INSERT INTO roles (name, all_access) VALUES ('Admin Klinik', false)
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_menus (role_id, menu_id)
SELECT r.id, m.id
FROM roles r
JOIN menus m ON m.parent_id IS NULL AND m.title <> 'Management'
WHERE r.name = 'Admin Klinik'
ON CONFLICT DO NOTHING;
