-- Contact of a clinic, set by its Owner in Setting > Profil Klinik (or by a
-- Superadmin in Management > Cabang). alamat and telp ("No HP") already exist
-- and are printed on the nota.
ALTER TABLE refbranch
    ADD COLUMN IF NOT EXISTS no_wa          varchar(20),   -- digits, optional leading +
    ADD COLUMN IF NOT EXISTS contact_person varchar(100),
    ADD COLUMN IF NOT EXISTS email          varchar(254),
    ADD COLUMN IF NOT EXISTS website        varchar(200);  -- http(s) address

-- Setting > Profil Klinik. Owners have the whole Setting group, so they get it;
-- Superadmin has every menu.
INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT p.id, 'Profil Klinik', 'building', '/setting/profil-klinik', 75
FROM menus p
WHERE p.title = 'Setting' AND p.parent_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM menus WHERE path = '/setting/profil-klinik');
