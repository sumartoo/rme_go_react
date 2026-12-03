-- Jenis klinik of each branch: 'Klinik Utama' or 'Klinik Pratama'.
-- The default fills every existing branch with 'Klinik Utama'.
ALTER TABLE refbranch ADD COLUMN IF NOT EXISTS jenis_klinik varchar(20) NOT NULL DEFAULT 'Klinik Utama';
ALTER TABLE refbranch ADD CONSTRAINT refbranch_jenis_klinik_check
    CHECK (jenis_klinik IN ('Klinik Utama', 'Klinik Pratama'));
