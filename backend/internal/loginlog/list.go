package loginlog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/pendaftaran"
)

// ListPage is one page of an audit log.
type ListPage[T any] struct {
	Rows            []T
	Total           int
	UnfilteredTotal int // without the search
}

// LogQuery describes an audit log table for ListLog. It is all fixed SQL, never
// from the request. The log is l and the users table u.
type LogQuery struct {
	Table      string
	TimeColumn string            // e.g. "l.login_at"
	Columns    string            // what scan reads
	Search     string            // condition on $4, the ILIKE pattern
	Sort       map[string]string // sort key to SQL
}

// ClinicTimestamp is the SQL for col as YYYY-MM-DD HH:MM:SS, clinic time.
func ClinicTimestamp(col string) string {
	return "to_char(" + col + " AT TIME ZONE '" + pendaftaran.ClinicTimeZone + "', 'YYYY-MM-DD HH24:MI:SS')"
}

// ListLog returns one page of the log rows the viewer may see (VisibleCond).
func ListLog[T any](ctx context.Context, pool *pgxpool.Pool, q LogQuery, lp ListParams, scan func(row pgx.CollectableRow, x *T) error) (ListPage[T], error) {
	page := ListPage[T]{Rows: []T{}}
	cond := fmt.Sprintf(` FROM %[1]s l
		LEFT JOIN users u ON u.id = l.user_id
		WHERE %[2]s >= ($2::date)::timestamp AT TIME ZONE '%[3]s'
		  AND %[2]s < ($3::date + 1)::timestamp AT TIME ZONE '%[3]s'
		  AND `, q.Table, q.TimeColumn, pendaftaran.ClinicTimeZone) + VisibleCond
	args := []any{lp.ViewerID, lp.From, lp.To}
	if err := pool.QueryRow(ctx, `SELECT count(*)`+cond, args...).Scan(&page.UnfilteredTotal); err != nil {
		return page, err
	}
	page.Total = page.UnfilteredTotal
	if lp.Search != "" {
		cond += " AND (" + q.Search + ")"
		args = append(args, "%"+EscapeLike(lp.Search)+"%")
		if err := pool.QueryRow(ctx, `SELECT count(*)`+cond, args...).Scan(&page.Total); err != nil {
			return page, err
		}
	}
	col, ok := q.Sort[lp.Sort]
	if !ok {
		col = q.TimeColumn
	}
	dir := "ASC"
	if lp.Desc {
		dir = "DESC"
	}
	n := len(args)
	rows, err := pool.Query(ctx, "SELECT "+q.Columns+cond+
		fmt.Sprintf(" ORDER BY %s %s NULLS LAST, l.id DESC LIMIT $%d OFFSET $%d", col, dir, n+1, n+2),
		append(args, lp.Limit, lp.Offset)...)
	if err != nil {
		return page, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		var x T
		err := scan(row, &x)
		return x, err
	})
	if err != nil {
		return page, err
	}
	page.Rows = append(page.Rows, found...)
	return page, nil
}
