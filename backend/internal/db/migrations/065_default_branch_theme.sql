-- Every user has a default clinic (users.default_branch). The app uses its
-- theme (refbranch_theme); a user with several branches can switch it in the
-- top bar. When it is empty or no longer one of the user's branches
-- (refbranchauth), the first of their branches by code is used instead.
ALTER TABLE users ADD COLUMN IF NOT EXISTS default_branch varchar(20)
    REFERENCES refbranch (kode) ON UPDATE CASCADE ON DELETE SET NULL;

UPDATE users u SET default_branch = (
    SELECT min(a.branch) FROM refbranchauth a JOIN refbranch b ON b.kode = a.branch WHERE a.userid = u.id::text)
WHERE default_branch IS NULL;

-- Look of a branch, set by its Owner in Setting > Tampilan. Only these fields
-- can be changed (no free CSS); the API checks that text on the colors stays
-- readable. No row = the app's default look.
CREATE TABLE IF NOT EXISTS refbranch_theme (
    kode          varchar(20) PRIMARY KEY REFERENCES refbranch (kode) ON UPDATE CASCADE ON DELETE CASCADE,
    display_name  varchar(50) NOT NULL DEFAULT '',  -- shown under "RME"; '' = the branch name
    primary_color char(7) NOT NULL CHECK (primary_color ~ '^#[0-9a-f]{6}$'),  -- buttons, links
    accent_color  char(7) NOT NULL CHECK (accent_color ~ '^#[0-9a-f]{6}$'),   -- active menu, headings
    sidebar_bg    char(7) NOT NULL CHECK (sidebar_bg ~ '^#[0-9a-f]{6}$'),
    sidebar_text  char(7) NOT NULL CHECK (sidebar_text ~ '^#[0-9a-f]{6}$'),
    logo          text NOT NULL DEFAULT '',  -- data:image/png|jpeg|webp;base64,... ('' = none)
    updated_at    timestamptz NOT NULL DEFAULT now(),
    updated_by    text NOT NULL DEFAULT ''
);

-- Setting > Tampilan. Owners have the whole Setting group, so they get it;
-- Superadmin has every menu.
INSERT INTO menus (parent_id, title, icon, path, sort_order)
SELECT p.id, 'Tampilan', 'palette', '/setting/tampilan', 80
FROM menus p
WHERE p.title = 'Setting' AND p.parent_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM menus WHERE path = '/setting/tampilan');
