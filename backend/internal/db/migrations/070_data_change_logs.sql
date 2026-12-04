-- Audit Trail > Change Data Log: what users change in the data
-- (backend/internal/changelog). Triggers write it, so no page can forget to.
--
-- The backend puts the signed-in user in the setting app.user_id of the
-- connection (db.Connect). Without it nothing is logged, which keeps
-- migrations and the lab import scripts out.
--
-- An update is one row per changed column. A new or deleted record is a single
-- row with column_name '' and the whole record as JSON.
CREATE TABLE IF NOT EXISTS data_change_logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     UUID NOT NULL, -- no foreign key: the log outlives the account
    table_name  TEXT NOT NULL,
    row_key     TEXT NOT NULL, -- primary key of the changed record
    action      TEXT NOT NULL CHECK (action IN ('Tambah', 'Ubah', 'Hapus')),
    column_name TEXT NOT NULL,
    old_value   TEXT,
    new_value   TEXT,
    changed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Only to pair a delete with an insert in the same transaction, see log_data_change.
    txid        BIGINT NOT NULL,
    row_hash    TEXT
);
CREATE INDEX IF NOT EXISTS data_change_logs_changed_at_idx ON data_change_logs (changed_at);
CREATE INDEX IF NOT EXISTS data_change_logs_deleted_hash_idx ON data_change_logs (txid, row_hash) WHERE action = 'Hapus';
CREATE INDEX IF NOT EXISTS data_change_logs_deleted_key_idx ON data_change_logs (txid, row_key) WHERE action = 'Hapus';

-- The value as it may be logged: never a password or key, no images.
CREATE OR REPLACE FUNCTION change_log_value(col TEXT, val TEXT) RETURNS TEXT
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN val IS NULL OR val = '' THEN val
        WHEN col ~* '(password|secret|clientkey|token)' THEN '(rahasia)'
        WHEN val LIKE 'data:image/%' THEN '(gambar)'
        ELSE left(val, 4000)
    END
$$;

-- Trigger function; its arguments are the primary key columns.
CREATE OR REPLACE FUNCTION log_data_change() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    actor  UUID := current_setting('app.user_id')::uuid;
    tx     BIGINT := pg_current_xact_id()::text::bigint;
    -- Who and when are in the log already.
    stamps CONSTANT TEXT[] := ARRAY['update_date', 'update_user', 'modifieddate', 'modifiedby', 'modifydate',
                                    'modifyby', 'updated_at', 'updated_by', 'updatedat', 'updatedby'];
    before JSONB;
    after  JSONB;
    image  JSONB;
    key    TEXT;
    hash   TEXT;
    prev   data_change_logs%ROWTYPE;
BEGIN
    IF TG_OP <> 'INSERT' THEN before := to_jsonb(OLD); END IF;
    IF TG_OP <> 'DELETE' THEN after := to_jsonb(NEW); END IF;
    SELECT COALESCE(string_agg(COALESCE(after, before) ->> c, ' / ' ORDER BY n), '') INTO key
    FROM unnest(TG_ARGV) WITH ORDINALITY AS pk(c, n);

    IF TG_OP <> 'UPDATE' THEN
        SELECT COALESCE(jsonb_object_agg(e.key, CASE WHEN jsonb_typeof(e.value) = 'string'
                   THEN to_jsonb(change_log_value(e.key, e.value #>> '{}')) ELSE e.value END), '{}')
        INTO image
        FROM jsonb_each(COALESCE(after, before)) e
        WHERE e.value <> 'null'::jsonb;
        hash := md5((image - 'id' - stamps)::text);
    END IF;

    IF TG_OP = 'DELETE' THEN
        INSERT INTO data_change_logs (user_id, table_name, row_key, action, column_name, old_value, txid, row_hash)
        VALUES (actor, TG_TABLE_NAME, key, 'Hapus', '', image::text, tx, hash);
        RETURN NULL;
    END IF;

    IF TG_OP = 'INSERT' THEN
        -- Several forms save their lines by deleting all of them and inserting
        -- them again. A line that comes back the same is no change, and one
        -- that comes back under the same key is an update. changed_at guards
        -- against an equal txid from another server after a restore.
        SELECT * INTO prev FROM data_change_logs l
        WHERE l.txid = tx AND l.row_hash = hash AND l.action = 'Hapus' AND l.table_name = TG_TABLE_NAME AND l.changed_at = now()
        LIMIT 1;
        IF NOT FOUND AND key <> '' THEN
            SELECT * INTO prev FROM data_change_logs l
            WHERE l.txid = tx AND l.row_key = key AND l.action = 'Hapus' AND l.table_name = TG_TABLE_NAME AND l.changed_at = now()
            LIMIT 1;
        END IF;
        IF prev.id IS NULL THEN
            INSERT INTO data_change_logs (user_id, table_name, row_key, action, column_name, new_value, txid)
            VALUES (actor, TG_TABLE_NAME, key, 'Tambah', '', image::text, tx);
            RETURN NULL;
        END IF;
        DELETE FROM data_change_logs WHERE id = prev.id;
        IF prev.row_hash = hash THEN
            RETURN NULL;
        END IF;
        before := prev.old_value::jsonb;
        after := image;
    END IF;

    INSERT INTO data_change_logs (user_id, table_name, row_key, action, column_name, old_value, new_value, txid)
    SELECT actor, TG_TABLE_NAME, key, 'Ubah', k, change_log_value(k, before ->> k), change_log_value(k, after ->> k), tx
    FROM (SELECT jsonb_object_keys(before) AS k UNION SELECT jsonb_object_keys(after)) AS cols
    WHERE k <> ALL (stamps)
      AND before -> k IS DISTINCT FROM after -> k
      AND COALESCE(before ->> k, '') <> COALESCE(after ->> k, '') -- NULL to '' is no change to the user
    ORDER BY k;
    RETURN NULL;
END
$$;

-- Puts the trigger on every table that does not have it yet, except the logs.
-- The backend calls it after the migrations, so new tables are covered too.
-- Returns the tables it may not touch (owned by another database user).
CREATE OR REPLACE FUNCTION attach_change_log_triggers() RETURNS SETOF TEXT
LANGUAGE plpgsql AS $$
DECLARE
    t RECORD;
BEGIN
    FOR t IN
        SELECT c.oid, c.relname,
               (SELECT string_agg(quote_literal(a.attname), ', ' ORDER BY array_position(i.indkey::int2[], a.attnum))
                FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
                WHERE i.indrelid = c.oid AND i.indisprimary) AS pk
        FROM pg_class c
        WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
          AND c.relname NOT IN ('schema_migrations', 'user_login_logs', 'user_page_logs', 'data_change_logs', 'complaint_ai_logs')
          AND NOT EXISTS (SELECT 1 FROM pg_trigger g WHERE g.tgrelid = c.oid AND g.tgname = 'log_data_change')
        ORDER BY c.relname
    LOOP
        BEGIN
            EXECUTE format('CREATE TRIGGER log_data_change AFTER INSERT OR UPDATE OR DELETE ON %s FOR EACH ROW
                            WHEN (current_setting(''app.user_id'', true) <> '''') EXECUTE FUNCTION log_data_change(%s)',
                           t.oid::regclass, COALESCE(t.pk, ''));
        EXCEPTION WHEN insufficient_privilege THEN
            RETURN NEXT t.relname;
        END;
    END LOOP;
END
$$;

INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT p.id, 'Change Data Log', 'circle', '/audit-trail/change-data-log', 30
FROM menus p
WHERE p.title = 'Audit Trail' AND p.parent_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM menus m WHERE m.path = '/audit-trail/change-data-log');
