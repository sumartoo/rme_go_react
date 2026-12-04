// Package loginlog records every successful login (user_login_logs) and serves
// Audit Trail > Riwayat Login. A role with all menus (Superadmin) sees every
// login; anyone else sees their own and those of users who share one of their
// branches (refbranchauth).
package loginlog

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type Page = ListPage[Row]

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

var query = LogQuery{
	Table:      "user_login_logs",
	TimeColumn: "l.login_at",
	Columns: `l.id, l.user_id::text, COALESCE(u.email, ''), ` + ClinicTimestamp("l.login_at") + `,
		COALESCE(host(l.ip_address), ''), l.browser, l.user_agent`,
	Search: `u.email ILIKE $4 OR l.user_id::text ILIKE $4 OR host(l.ip_address) ILIKE $4 OR l.browser ILIKE $4`,
	Sort: map[string]string{
		"loginAt":   "l.login_at",
		"email":     "u.email",
		"ipAddress": "l.ip_address",
		"browser":   "NULLIF(l.browser, '')",
	},
}

// VisibleCond limits the rows of a log table l to what user $1 may see: all of
// them for a role with all menus, otherwise their own and those of users who
// share one of their branches.
const VisibleCond = `(l.user_id = $1::uuid
	       OR EXISTS (SELECT 1 FROM users v JOIN roles r ON r.id = v.role_id WHERE v.id = $1::uuid AND r.all_access)
	       OR l.user_id::text IN (SELECT o.userid FROM refbranchauth m JOIN refbranchauth o ON o.branch = m.branch
	                              WHERE m.userid = ($1::uuid)::text))`

// EscapeLike makes s match literally inside an ILIKE pattern.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (p *PostgresRepository) List(ctx context.Context, lp ListParams) (Page, error) {
	return ListLog(ctx, p.pool, query, lp, func(row pgx.CollectableRow, x *Row) error {
		return row.Scan(&x.ID, &x.UserID, &x.Email, &x.LoginAt, &x.IPAddress, &x.Browser, &x.UserAgent)
	})
}
