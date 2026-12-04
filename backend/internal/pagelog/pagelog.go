// Package pagelog records every page a user opens (user_page_logs) and serves
// Audit Trail > Riwayat Open Page. Who sees which rows follows the login log
// (see loginlog.VisibleCond).
package pagelog

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/loginlog"
)

// Entry is a page being opened.
type Entry struct {
	UserID  string
	Path    string
	Menu    string
	SubMenu string // "" for a top-level page such as Home
}

// Row is one opened page as listed.
type Row struct {
	ID       int64  `json:"id"`
	UserID   string `json:"userId"`
	Email    string `json:"email"` // "" when the account no longer exists
	Path     string `json:"path"`
	Menu     string `json:"menu"`
	SubMenu  string `json:"subMenu"`
	OpenedAt string `json:"openedAt"` // YYYY-MM-DD HH:MM:SS, clinic time
}

type Page = loginlog.ListPage[Row]

type Repository interface {
	Record(ctx context.Context, e Entry) error
	List(ctx context.Context, p loginlog.ListParams) (Page, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (p *PostgresRepository) Record(ctx context.Context, e Entry) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO user_page_logs (user_id, path, menu, sub_menu) VALUES ($1, $2, $3, $4)`,
		e.UserID, e.Path, e.Menu, e.SubMenu)
	return err
}

var query = loginlog.LogQuery{
	Table:      "user_page_logs",
	TimeColumn: "l.opened_at",
	Columns: `l.id, l.user_id::text, COALESCE(u.email, ''), l.path, l.menu, l.sub_menu, ` +
		loginlog.ClinicTimestamp("l.opened_at"),
	Search: `u.email ILIKE $4 OR l.user_id::text ILIKE $4 OR l.menu ILIKE $4 OR l.sub_menu ILIKE $4 OR l.path ILIKE $4`,
	Sort: map[string]string{
		"openedAt": "l.opened_at",
		"email":    "u.email",
		"menu":     "l.menu",
		"subMenu":  "NULLIF(l.sub_menu, '')",
		"path":     "l.path",
	},
}

func (p *PostgresRepository) List(ctx context.Context, lp loginlog.ListParams) (Page, error) {
	return loginlog.ListLog(ctx, p.pool, query, lp, func(row pgx.CollectableRow, x *Row) error {
		return row.Scan(&x.ID, &x.UserID, &x.Email, &x.Path, &x.Menu, &x.SubMenu, &x.OpenedAt)
	})
}
