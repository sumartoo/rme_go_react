-- Audit Trail > Riwayat Login: where each login came from. Logins recorded
-- before this migration keep NULL/empty values.
ALTER TABLE user_login_logs
    ADD COLUMN IF NOT EXISTS ip_address INET,
    ADD COLUMN IF NOT EXISTS browser    TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS user_agent TEXT NOT NULL DEFAULT '';
