-- One demo user per role from 062, all with password Medika123 (the same
-- public password as db.DemoPassword): change or delete them on a real server.
--   Superadmin  atosumarto@gmail.com (062); no public-password Superadmin
--   Owner       owner@medika.com
--   Admin       admin@medika.com
--   CS          cs@medika.com
--   Perawat     perawat@medika.com
--   Dokter      dokter@medika.com
--   Kasir       kasir@medika.com
--   Marketing   marketing@medika.com
-- An existing account gets the role; its password is kept.
INSERT INTO users (id, email, password_hash, role_id)
SELECT gen_random_uuid(), v.email,
       '$2a$12$DWVUahTdb07g9hknOh3T4Oq5wKSVIQk.1wFqQ02bo6rv25Gev8.1W',
       r.id
FROM (VALUES ('owner@medika.com', 'Owner'),
             ('admin@medika.com', 'Admin'),
             ('cs@medika.com', 'CS'),
             ('perawat@medika.com', 'Perawat'),
             ('dokter@medika.com', 'Dokter'),
             ('kasir@medika.com', 'Kasir'),
             ('marketing@medika.com', 'Marketing')) AS v (email, role_name)
JOIN roles r ON r.name = v.role_name
ON CONFLICT (email) DO UPDATE SET role_id = EXCLUDED.role_id;

-- They work at Klinik Medika (MED), so their data and the Staf page show it.
-- Branches they already have are kept.
INSERT INTO refbranchauth (branch, userid)
SELECT b.kode, u.id::text
FROM users u
JOIN refbranch b ON b.kode = 'MED'
WHERE u.email IN ('owner@medika.com', 'admin@medika.com', 'cs@medika.com', 'perawat@medika.com',
                  'dokter@medika.com', 'kasir@medika.com', 'marketing@medika.com')
ON CONFLICT DO NOTHING;
