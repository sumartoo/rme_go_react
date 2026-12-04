// Package pagelog records every page a user opens (user_page_logs) and serves
// Audit Trail > Riwayat Open Page. Who sees which rows follows the login log
// (see loginlog.VisibleCond).
package pagelog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/loginlog"
	"github.com/example/be_jwt_golang/backend/internal/pendaftaran"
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

type Page struct {
	Rows            []Row
	Total           int
	UnfilteredTotal int
}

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

// sortColumns are the sortable columns (fixed SQL, never from the request).
var sortColumns = map[string]string{
	"openedAt": "l.opened_at",
	"email":    "u.email",
	"menu":     "l.menu",
	"subMenu":  "NULLIF(l.sub_menu, '')",
	"path":     "l.path",
}

const fromWhere = ` FROM user_page_logs l
	LEFT JOIN users u ON u.id = l.user_id
	WHERE l.opened_at >= ($2::date)::timestamp AT TIME ZONE '` + pendaftaran.ClinicTimeZone + `'
	  AND l.opened_at < ($3::date + 1)::timestamp AT TIME ZONE '` + pendaftaran.ClinicTimeZone + `'
	  AND ` + loginlog.VisibleCond

const searchCond = ` AND (u.email ILIKE $4 OR l.user_id::text ILIKE $4
	OR l.menu ILIKE $4 OR l.sub_menu ILIKE $4 OR l.path ILIKE $4)`

func (p *PostgresRepository) List(ctx context.Context, lp loginlog.ListParams) (Page, error) {
	page := Page{Rows: []Row{}}
	args := []any{lp.ViewerID, lp.From, lp.To}
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+fromWhere, args...).Scan(&page.UnfilteredTotal); err != nil {
		return page, err
	}
	page.Total = page.UnfilteredTotal
	cond := fromWhere
	if lp.Search != "" {
		cond += searchCond
		args = append(args, "%"+loginlog.EscapeLike(lp.Search)+"%")
		if err := p.pool.QueryRow(ctx, `SELECT count(*)`+cond, args...).Scan(&page.Total); err != nil {
			return page, err
		}
	}
	col, ok := sortColumns[lp.Sort]
	if !ok {
		col = sortColumns["openedAt"]
	}
	dir := "ASC"
	if lp.Desc {
		dir = "DESC"
	}
	n := len(args)
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT l.id, l.user_id::text, COALESCE(u.email, ''), l.path, l.menu, l.sub_menu,
			to_char(l.opened_at AT TIME ZONE '%s', 'YYYY-MM-DD HH24:MI:SS')
		%s ORDER BY %s %s NULLS LAST, l.id DESC LIMIT $%d OFFSET $%d`, pendaftaran.ClinicTimeZone, cond, col, dir, n+1, n+2),
		append(args, lp.Limit, lp.Offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Row
		if err := rows.Scan(&x.ID, &x.UserID, &x.Email, &x.Path, &x.Menu, &x.SubMenu, &x.OpenedAt); err != nil {
			return page, err
		}
		page.Rows = append(page.Rows, x)
	}
	return page, rows.Err()
}
