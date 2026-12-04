// Package loginlog records every successful login (user_login_logs) and serves
// Audit Trail > Riwayat Login. A role with all menus (Superadmin) sees every
// login; anyone else sees their own and those of users who share one of their
// branches (refbranchauth).
package loginlog

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/pendaftaran"
)

// Row is one login as listed.
type Row struct {
	ID      int64  `json:"id"`
	UserID  string `json:"userId"`
	Email   string `json:"email"`   // "" when the account no longer exists
	LoginAt string `json:"loginAt"` // YYYY-MM-DD HH:MM:SS, clinic time
	// The client; all "" for logins recorded before migration 068.
	IPAddress string `json:"ipAddress"`
	Browser   string `json:"browser"`   // e.g. "Chrome 142 (Windows)"
	UserAgent string `json:"userAgent"` // the header Browser was read from
}

// ListParams selects one page of logins.
type ListParams struct {
	ViewerID string // always applied: what this user may see
	From, To string // YYYY-MM-DD, inclusive, clinic dates
	Search   string // part of the email, user id, IP address or browser
	Sort     string
	Desc     bool
	Limit    int
	Offset   int
}

type Page struct {
	Rows            []Row
	Total           int
	UnfilteredTotal int
}

type Repository interface {
	List(ctx context.Context, p ListParams) (Page, error)
}

type PostgresRepository struct {
	pool      *pgxpool.Pool
	proxyHops int
}

// NewPostgresRepository takes the number of proxies in front of the backend,
// needed to find the client's address (see clientIP).
func NewPostgresRepository(pool *pgxpool.Pool, proxyHops int) *PostgresRepository {
	return &PostgresRepository{pool: pool, proxyHops: proxyHops}
}

// RecordLogin stores a login that happens now, with the address and browser r came from.
func (p *PostgresRepository) RecordLogin(r *http.Request, userID string) error {
	ua := cleanUserAgent(r.UserAgent())
	_, err := p.pool.Exec(r.Context(), `INSERT INTO user_login_logs (user_id, ip_address, browser, user_agent)
		VALUES ($1, NULLIF($2::text, '')::inet, $3, $4)`, userID, clientIP(r, p.proxyHops), browserName(ua), ua)
	return err
}

// sortColumns are the sortable columns (fixed SQL, never from the request).
var sortColumns = map[string]string{
	"loginAt":   "l.login_at",
	"email":     "u.email",
	"ipAddress": "l.ip_address",
	"browser":   "NULLIF(l.browser, '')",
}

// Sortable reports whether key is a sort column.
func Sortable(key string) bool {
	_, ok := sortColumns[key]
	return ok
}

// VisibleCond limits the rows of a log table l to what user $1 may see: all of
// them for a role with all menus, otherwise their own and those of users who
// share one of their branches.
const VisibleCond = `(l.user_id = $1::uuid
	       OR EXISTS (SELECT 1 FROM users v JOIN roles r ON r.id = v.role_id WHERE v.id = $1::uuid AND r.all_access)
	       OR l.user_id::text IN (SELECT o.userid FROM refbranchauth m JOIN refbranchauth o ON o.branch = m.branch
	                              WHERE m.userid = ($1::uuid)::text))`

const fromWhere = ` FROM user_login_logs l
	LEFT JOIN users u ON u.id = l.user_id
	WHERE l.login_at >= ($2::date)::timestamp AT TIME ZONE '` + pendaftaran.ClinicTimeZone + `'
	  AND l.login_at < ($3::date + 1)::timestamp AT TIME ZONE '` + pendaftaran.ClinicTimeZone + `'
	  AND ` + VisibleCond

const searchCond = ` AND (u.email ILIKE $4 OR l.user_id::text ILIKE $4
	OR host(l.ip_address) ILIKE $4 OR l.browser ILIKE $4)`

// EscapeLike makes s match literally inside an ILIKE pattern.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (p *PostgresRepository) List(ctx context.Context, lp ListParams) (Page, error) {
	page := Page{Rows: []Row{}}
	args := []any{lp.ViewerID, lp.From, lp.To}
	if err := p.pool.QueryRow(ctx, `SELECT count(*)`+fromWhere, args...).Scan(&page.UnfilteredTotal); err != nil {
		return page, err
	}
	page.Total = page.UnfilteredTotal
	cond := fromWhere
	if lp.Search != "" {
		cond += searchCond
		args = append(args, "%"+EscapeLike(lp.Search)+"%")
		if err := p.pool.QueryRow(ctx, `SELECT count(*)`+cond, args...).Scan(&page.Total); err != nil {
			return page, err
		}
	}
	col, ok := sortColumns[lp.Sort]
	if !ok {
		col = sortColumns["loginAt"]
	}
	dir := "ASC"
	if lp.Desc {
		dir = "DESC"
	}
	n := len(args)
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`SELECT l.id, l.user_id::text, COALESCE(u.email, ''),
			to_char(l.login_at AT TIME ZONE '%s', 'YYYY-MM-DD HH24:MI:SS'),
			COALESCE(host(l.ip_address), ''), l.browser, l.user_agent
		%s ORDER BY %s %s NULLS LAST, l.id DESC LIMIT $%d OFFSET $%d`, pendaftaran.ClinicTimeZone, cond, col, dir, n+1, n+2),
		append(args, lp.Limit, lp.Offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Row
		if err := rows.Scan(&x.ID, &x.UserID, &x.Email, &x.LoginAt, &x.IPAddress, &x.Browser, &x.UserAgent); err != nil {
			return page, err
		}
		page.Rows = append(page.Rows, x)
	}
	return page, rows.Err()
}
