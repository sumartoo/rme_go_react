// Package theme gives each branch its own look (refbranch_theme) and each user
// a default clinic (users.default_branch) whose look the app uses.
//
// Owners change the look of their own branches in Setting > Tampilan. Only a
// few fields can be set: colors, a display name and a logo, never free CSS,
// and the colors must keep text readable (see validate.go).
package theme

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/branchauth"
)

var ErrNotFound = errors.New("not found")

// Theme is the look of one branch.
type Theme struct {
	DisplayName  string    `json:"displayName"`
	PrimaryColor string    `json:"primaryColor"`
	AccentColor  string    `json:"accentColor"`
	SidebarBg    string    `json:"sidebarBg"`
	SidebarText  string    `json:"sidebarText"`
	Logo         string    `json:"logo"` // data URL, "" = none
	UpdatedAt    time.Time `json:"updatedAt"`
	UpdatedBy    string    `json:"updatedBy"`
}

// BranchTheme is one of the caller's branches with its look (nil = default).
type BranchTheme struct {
	Kode  string `json:"kode"`
	Nama  string `json:"nama"`
	Theme *Theme `json:"theme"`
}

type Repository interface {
	// Branches returns the user's branches by code and their stored default.
	Branches(ctx context.Context, userID string) ([]branchauth.Branch, string, error)
	SetDefault(ctx context.Context, userID, kode string) error
	// Themes returns the stored looks of the given branches by code.
	Themes(ctx context.Context, kodes []string) (map[string]Theme, error)
	Save(ctx context.Context, kode string, t Theme) (Theme, error)
	Delete(ctx context.Context, kode string) error
}

// Resolve picks the user's default clinic: the stored one while it is still
// one of their branches, else the first branch. "" when they have none.
func Resolve(branches []branchauth.Branch, stored string) string {
	if branchauth.Has(branches, stored) {
		return stored
	}
	if len(branches) > 0 {
		return branches[0].Kode
	}
	return ""
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (p *PostgresRepository) Branches(ctx context.Context, userID string) ([]branchauth.Branch, string, error) {
	var stored *string
	err := p.pool.QueryRow(ctx, `SELECT default_branch FROM users WHERE id = $1`, userID).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	list, err := branchauth.ForUser(ctx, p.pool, userID)
	if err != nil {
		return nil, "", err
	}
	if stored == nil {
		return list, "", nil
	}
	return list, *stored, nil
}

func (p *PostgresRepository) SetDefault(ctx context.Context, userID, kode string) error {
	_, err := p.pool.Exec(ctx, `UPDATE users SET default_branch = $2 WHERE id = $1`, userID, kode)
	return err
}

const themeColumns = `display_name, primary_color, accent_color, sidebar_bg, sidebar_text, logo, updated_at, updated_by`

func scanTheme(r pgx.Row, t *Theme) error {
	return r.Scan(&t.DisplayName, &t.PrimaryColor, &t.AccentColor, &t.SidebarBg, &t.SidebarText, &t.Logo, &t.UpdatedAt, &t.UpdatedBy)
}

func (p *PostgresRepository) Themes(ctx context.Context, kodes []string) (map[string]Theme, error) {
	rows, err := p.pool.Query(ctx, `SELECT kode, `+themeColumns+` FROM refbranch_theme WHERE kode = ANY($1)`, kodes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Theme{}
	for rows.Next() {
		var kode string
		var t Theme
		if err := rows.Scan(&kode, &t.DisplayName, &t.PrimaryColor, &t.AccentColor, &t.SidebarBg, &t.SidebarText, &t.Logo, &t.UpdatedAt, &t.UpdatedBy); err != nil {
			return nil, err
		}
		out[kode] = t
	}
	return out, rows.Err()
}

func (p *PostgresRepository) Save(ctx context.Context, kode string, t Theme) (Theme, error) {
	var out Theme
	err := scanTheme(p.pool.QueryRow(ctx, `
		INSERT INTO refbranch_theme (kode, display_name, primary_color, accent_color, sidebar_bg, sidebar_text, logo, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now(), $8)
		ON CONFLICT (kode) DO UPDATE SET
			display_name = EXCLUDED.display_name, primary_color = EXCLUDED.primary_color,
			accent_color = EXCLUDED.accent_color, sidebar_bg = EXCLUDED.sidebar_bg,
			sidebar_text = EXCLUDED.sidebar_text, logo = EXCLUDED.logo,
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+themeColumns,
		kode, t.DisplayName, t.PrimaryColor, t.AccentColor, t.SidebarBg, t.SidebarText, t.Logo, t.UpdatedBy), &out)
	return out, err
}

func (p *PostgresRepository) Delete(ctx context.Context, kode string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM refbranch_theme WHERE kode = $1`, kode)
	return err
}
