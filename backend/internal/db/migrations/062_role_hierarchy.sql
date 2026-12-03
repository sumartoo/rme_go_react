-- Role hierarchy, from the top:
--   1 Superadmin  developers: every menu (all_access), every branch
--   2 Owner       clinic owner (what /register gives): every menu except Management
--   3 Admin       clinic admin: operations, master data and reports, no owner-only finance
--   4 CS          front office: patient registration
--   5 Perawat     nurse: nurse examinations
--   6 Dokter      doctor: doctor examinations and diagnoses
--   7 Kasir       cashier: payments and sales reports
--   8 Marketing   corporate clients, MCU packages and their reports
--
-- roles.level orders the roles (1 = highest); roles made later in the app have
-- no level and are listed last. Menus can still be changed in Management > Role.

ALTER TABLE roles ADD COLUMN IF NOT EXISTS level INT;

-- Existing roles are renamed so their users keep a role:
--   Admin (all_access)  -> Superadmin
--   Admin Klinik (060)  -> Owner
--   Pendaftaran         -> CS
UPDATE roles SET name = 'Superadmin' WHERE name = 'Admin' AND all_access
    AND NOT EXISTS (SELECT 1 FROM roles WHERE name = 'Superadmin');
UPDATE roles SET name = 'Owner' WHERE name = 'Admin Klinik'
    AND NOT EXISTS (SELECT 1 FROM roles WHERE name = 'Owner');
UPDATE roles SET name = 'CS' WHERE name = 'Pendaftaran'
    AND NOT EXISTS (SELECT 1 FROM roles WHERE name = 'CS');

INSERT INTO roles (name, all_access) VALUES
    ('Superadmin', true), ('Owner', false), ('Admin', false), ('CS', false),
    ('Perawat', false), ('Dokter', false), ('Kasir', false), ('Marketing', false)
ON CONFLICT (name) DO NOTHING;

UPDATE roles r SET level = v.level, all_access = (v.level = 1)
FROM (VALUES ('Superadmin', 1), ('Owner', 2), ('Admin', 3), ('CS', 4),
             ('Perawat', 5), ('Dokter', 6), ('Kasir', 7), ('Marketing', 8)) AS v (name, level)
WHERE r.name = v.name;

-- Menus of roles 2-8 are replaced. A row with child NULL grants the whole
-- group (including children added later); otherwise only that child.
DELETE FROM role_menus WHERE role_id IN (SELECT id FROM roles WHERE level BETWEEN 2 AND 8);

INSERT INTO role_menus (role_id, menu_id)
SELECT DISTINCT r.id, COALESCE(c.id, p.id)
FROM (VALUES
    -- Owner: everything except Management
    ('Owner', 'Home', NULL),
    ('Owner', 'Master Data', NULL),
    ('Owner', 'Setting', NULL),
    ('Owner', 'MCU', NULL),
    ('Owner', 'Report', NULL),
    ('Owner', 'Master Data Klinik', NULL),
    ('Owner', 'Front Office Klinik', NULL),
    ('Owner', 'Transaksi Klinik', NULL),
    ('Owner', 'Report Klinik', NULL),
    ('Owner', 'Stok Farmasi', NULL),
    ('Owner', 'Upload', NULL),
    ('Owner', 'Screening Covid 19', NULL),
    ('Owner', 'Medical Check Up', NULL),
    ('Owner', 'Master Data Satu Sehat', NULL),
    ('Owner', 'Report Satu Sehat', NULL),

    -- Admin: like Owner, without Setting (prices), Upload > Menu/MenuLog,
    -- Report Pendapatan and Stok Farmasi > Analitik
    ('Admin', 'Home', NULL),
    ('Admin', 'Master Data', NULL),
    ('Admin', 'MCU', NULL),
    ('Admin', 'Report', NULL),
    ('Admin', 'Master Data Klinik', NULL),
    ('Admin', 'Front Office Klinik', NULL),
    ('Admin', 'Transaksi Klinik', NULL),
    ('Admin', 'Screening Covid 19', NULL),
    ('Admin', 'Medical Check Up', NULL),
    ('Admin', 'Master Data Satu Sehat', NULL),
    ('Admin', 'Report Satu Sehat', NULL),
    ('Admin', 'Upload', 'Files'),
    ('Admin', 'Upload', 'Multi Invoice'),
    ('Admin', 'Upload', 'Check Status Mcu'),
    ('Admin', 'Stok Farmasi', 'Stok Opname'),
    ('Admin', 'Stok Farmasi', 'Stok Adjusment'),
    ('Admin', 'Stok Farmasi', 'Stok Alert'),
    ('Admin', 'Stok Farmasi', 'Stok Trace'),
    ('Admin', 'Report Klinik', 'Raw Data Pengobatan'),
    ('Admin', 'Report Klinik', 'Penjualan Obat'),
    ('Admin', 'Report Klinik', 'Penjualan Tindakan'),
    ('Admin', 'Report Klinik', 'Penjualan Penunjang'),
    ('Admin', 'Report Klinik', 'Penjualan OTC'),
    ('Admin', 'Report Klinik', 'Pasien Baru'),
    ('Admin', 'Report Klinik', 'Rekap Asuransi'),
    ('Admin', 'Report Klinik', 'Transaksi Harian'),
    ('Admin', 'Report Klinik', 'All Stok'),
    ('Admin', 'Report Klinik', 'Rujukan'),
    ('Admin', 'Report Klinik', 'Penjualan Softdrink'),
    ('Admin', 'Report Klinik', 'Pendaftaran'),
    ('Admin', 'Report Klinik', 'Report Diagnosa'),
    ('Admin', 'Report Klinik', 'Report ICD Dinkes'),

    -- CS: patient registration
    ('CS', 'Home', NULL),
    ('CS', 'Front Office Klinik', NULL),
    ('CS', 'Master Data Klinik', 'Pasien'),
    ('CS', 'Master Data Klinik', 'Dokter'),
    ('CS', 'Master Data Klinik', 'Jaminan Kesehatan'),
    ('CS', 'Master Data', 'Pasien'),
    ('CS', 'Master Data', 'Perusahaan'),
    ('CS', 'MCU', 'Pendaftaran'),
    ('CS', 'MCU', 'Konfirmasi Kehadiran'),
    ('CS', 'MCU', 'Search Data'),
    ('CS', 'Report Klinik', 'Pendaftaran'),
    ('CS', 'Report Klinik', 'Pasien Baru'),

    -- Perawat: nurse examinations
    ('Perawat', 'Home', NULL),
    ('Perawat', 'Front Office Klinik', 'Riwayat Pasien'),
    ('Perawat', 'Transaksi Klinik', 'Pemeriksaan Perawat'),
    ('Perawat', 'Screening Covid 19', NULL),
    ('Perawat', 'MCU', 'Mulai Pemeriksaan'),
    ('Perawat', 'MCU', 'Pemeriksaan'),
    ('Perawat', 'MCU', 'Search Data'),
    ('Perawat', 'MCU', 'Pemeriksaan Fisik'),
    ('Perawat', 'MCU', 'Riwayat Medis'),
    ('Perawat', 'MCU', 'Pemeriksaan Audiometri'),
    ('Perawat', 'MCU', 'Riwayat Kesehatan Keluarga'),
    ('Perawat', 'MCU', 'Riwayat Khusus wanita'),
    ('Perawat', 'MCU', 'Riwayat Opname & Operasi'),
    ('Perawat', 'MCU', 'Kebiasaan Pasien'),
    ('Perawat', 'MCU', 'Riwayat Pekerjaan'),
    ('Perawat', 'MCU', 'Anamnesa'),
    ('Perawat', 'MCU', 'EKG'),
    ('Perawat', 'MCU', 'EKG TreadMill'),
    ('Perawat', 'MCU', 'Spirometry'),

    -- Dokter: doctor examinations, MCU results and diagnoses
    ('Dokter', 'Home', NULL),
    ('Dokter', 'Front Office Klinik', 'Riwayat Pasien'),
    ('Dokter', 'Transaksi Klinik', 'Pemeriksaan Dokter'),
    ('Dokter', 'Master Data Klinik', 'ICD'),
    ('Dokter', 'MCU', NULL),
    ('Dokter', 'Medical Check Up', NULL),
    ('Dokter', 'Report Klinik', 'Report Diagnosa'),
    ('Dokter', 'Report Klinik', 'Report ICD Dinkes'),

    -- Kasir: payments and sales reports
    ('Kasir', 'Home', NULL),
    ('Kasir', 'Transaksi Klinik', 'Pengobatan'),
    ('Kasir', 'Transaksi Klinik', 'Faktur'),
    ('Kasir', 'Transaksi Klinik', 'Proses Obat'),
    ('Kasir', 'Report', 'Invoice'),
    ('Kasir', 'Upload', 'Multi Invoice'),
    ('Kasir', 'Report Klinik', 'Penjualan Obat'),
    ('Kasir', 'Report Klinik', 'Penjualan Tindakan'),
    ('Kasir', 'Report Klinik', 'Penjualan Penunjang'),
    ('Kasir', 'Report Klinik', 'Penjualan OTC'),
    ('Kasir', 'Report Klinik', 'Penjualan Softdrink'),
    ('Kasir', 'Report Klinik', 'Rekap Asuransi'),
    ('Kasir', 'Report Klinik', 'Transaksi Harian'),

    -- Marketing: corporate clients, MCU packages and their reports
    ('Marketing', 'Home', NULL),
    ('Marketing', 'Master Data', 'Perusahaan'),
    ('Marketing', 'Master Data', 'MCU'),
    ('Marketing', 'Setting', 'Paket Price'),
    ('Marketing', 'MCU', 'Search Data'),
    ('Marketing', 'Report', NULL),
    ('Marketing', 'Report Klinik', 'Pasien Baru'),
    ('Marketing', 'Report Klinik', 'Rujukan')
) AS g (role_name, parent_title, child_title)
JOIN roles r ON r.name = g.role_name
JOIN menus p ON p.title = g.parent_title AND p.parent_id IS NULL
LEFT JOIN menus c ON c.parent_id = p.id AND c.title = g.child_title
WHERE g.child_title IS NULL OR c.id IS NOT NULL;

-- The demo admin (renamed to Superadmin above) moves to the new Admin role:
-- its password is public (db.DemoPassword), so it must not have every menu.
UPDATE users SET role_id = (SELECT id FROM roles WHERE name = 'Admin')
WHERE email = 'admin@medika.com';

-- Superadmin user for the developer (password Medika123, change it after the
-- first login). An existing account only gets the role, its password is kept.
INSERT INTO users (id, email, password_hash, role_id)
SELECT gen_random_uuid(), 'atosumarto@gmail.com',
       '$2a$12$DWVUahTdb07g9hknOh3T4Oq5wKSVIQk.1wFqQ02bo6rv25Gev8.1W',
       (SELECT id FROM roles WHERE name = 'Superadmin')
ON CONFLICT (email) DO UPDATE SET role_id = EXCLUDED.role_id;

-- Superadmins see the data of every existing branch.
INSERT INTO refbranchauth (branch, userid)
SELECT b.kode, u.id::text
FROM users u
JOIN roles r ON r.id = u.role_id AND r.name = 'Superadmin'
CROSS JOIN refbranch b
ON CONFLICT DO NOTHING;
