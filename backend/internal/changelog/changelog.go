// Package changelog serves Audit Trail > Change Data Log: which user changed
// which column of which table, with the value before and after. Database
// triggers write the log (data_change_logs, migration 070); this package only
// reads it. Who sees which rows follows the login log (loginlog.VisibleCond).
package changelog

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/httpx"
	"github.com/example/be_jwt_golang/backend/internal/loginlog"
)

// PagePath is the menu item that grants access to the list
// (seeded by 070_data_change_logs.sql).
const PagePath = "/audit-trail/change-data-log"

// Row is one changed column, or a whole record that was added or deleted.
type Row struct {
	ID        int64   `json:"id"`
	UserID    string  `json:"userId"`
	Email     string  `json:"email"` // "" when the account no longer exists
	Table     string  `json:"table"`
	RowKey    string  `json:"rowKey"`   // primary key of the record
	Action    string  `json:"action"`   // Tambah, Ubah or Hapus
	Column    string  `json:"column"`   // "" for Tambah and Hapus: the values are the record as JSON
	OldValue  *string `json:"oldValue"` // null when there was none
	NewValue  *string `json:"newValue"`
	ChangedAt string  `json:"changedAt"` // YYYY-MM-DD HH:MM:SS, clinic time
}

type Page = loginlog.ListPage[Row]

type Repository interface {
	List(ctx context.Context, p loginlog.ListParams) (Page, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

var query = loginlog.LogQuery{
	Table:      "data_change_logs",
	TimeColumn: "l.changed_at",
	Columns: `l.id, l.user_id::text, COALESCE(u.email, ''), l.table_name, l.row_key, l.action, l.column_name,
		l.old_value, l.new_value, ` + loginlog.ClinicTimestamp("l.changed_at"),
	Search: `u.email ILIKE $4 OR l.user_id::text ILIKE $4 OR l.table_name ILIKE $4 OR l.row_key ILIKE $4
		OR l.action ILIKE $4 OR l.column_name ILIKE $4 OR l.old_value ILIKE $4 OR l.new_value ILIKE $4`,
	Sort: map[string]string{
		"changedAt": "l.changed_at",
		"email":     "u.email",
		"table":     "l.table_name",
		"action":    "l.action",
		"column":    "NULLIF(l.column_name, '')",
	},
}

func (p *PostgresRepository) List(ctx context.Context, lp loginlog.ListParams) (Page, error) {
	return loginlog.ListLog(ctx, p.pool, query, lp, func(row pgx.CollectableRow, x *Row) error {
		return row.Scan(&x.ID, &x.UserID, &x.Email, &x.Table, &x.RowKey, &x.Action, &x.Column, &x.OldValue, &x.NewValue, &x.ChangedAt)
	})
}

type Handler struct {
	repo Repository
	now  func() time.Time
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo, now: time.Now}
}

// Routes registers the list for roles that can open PagePath. Nothing in the
// API changes or deletes the log.
func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	mux.Handle("GET /api/audit-trail/change-data-log", requireAuth(requireMenu(PagePath)(http.HandlerFunc(h.List))))
}

// List returns one page of changes the caller may see, newest first.
//
// Query: see loginlog.ParseListParams; q searches every column except the time;
// sort is changedAt, email, table, action or column.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := loginlog.ParseListParams(w, r, h.now(), "changedAt", func(key string) bool { return query.Sort[key] != "" })
	if !ok {
		return
	}
	res, err := h.repo.List(r.Context(), p)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"rows": res.Rows, "total": res.Total, "unfilteredTotal": res.UnfilteredTotal, "from": p.From, "to": p.To,
	})
}
