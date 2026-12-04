package loginlog

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/httpx"
	"github.com/example/be_jwt_golang/backend/internal/pendaftaran"
)

// PagePath is the menu item that grants access to this endpoint
// (seeded by 067_user_login_logs.sql).
const PagePath = "/audit-trail/riwayat-login"

// MaxPageSize caps one request; exports ask for up to this many rows.
const MaxPageSize = 5000

// DefaultDays is the default period, ending today.
const DefaultDays = 30

type Handler struct {
	repo Repository
	now  func() time.Time
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo, now: time.Now}
}

// Routes registers the endpoint for callers whose role can open PagePath. The
// log is read-only: nothing in the API changes or deletes it.
func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	mux.Handle("GET /api/audit-trail/riwayat-login", requireAuth(requireMenu(PagePath)(http.HandlerFunc(h.List))))
}

func intParam(r *http.Request, name string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}

// ParseListParams reads the query of an audit log list, answering 400 and
// returning false when it is invalid: from, to (YYYY-MM-DD, default the last 30
// days), q, sort, dir, page, size (1..5000). A sort key that is not sortable
// becomes timeKey, newest first.
func ParseListParams(w http.ResponseWriter, r *http.Request, now time.Time, timeKey string, sortable func(string) bool) (ListParams, bool) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if to == "" {
		to = pendaftaran.ClinicToday(now)
	}
	toDate, err := time.Parse(time.DateOnly, to)
	if err == nil && from == "" {
		from = toDate.AddDate(0, 0, -(DefaultDays - 1)).Format(time.DateOnly)
	}
	fromDate, fromErr := time.Parse(time.DateOnly, from)
	if err != nil || fromErr != nil || toDate.Before(fromDate) {
		httpx.WriteValidation(w, httpx.FieldErrors{"from": "Use a valid date range (YYYY-MM-DD, from ≤ to)"})
		return ListParams{}, false
	}
	size := intParam(r, "size", 20, 1, MaxPageSize)
	page := intParam(r, "page", 1, 1, 1_000_000)
	sort, desc := q.Get("sort"), q.Get("dir") != "asc"
	if !sortable(sort) {
		sort, desc = timeKey, true
	}
	id, _ := auth.IdentityFrom(r.Context())
	return ListParams{
		ViewerID: id.UserID, From: from, To: to, Search: strings.TrimSpace(q.Get("q")),
		Sort: sort, Desc: desc, Limit: size, Offset: (page - 1) * size,
	}, true
}

// List returns one page of logins the caller may see, newest first.
//
// Query: see ParseListParams; q searches email, user id, IP address and
// browser; sort is loginAt, email, ipAddress or browser.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := ParseListParams(w, r, h.now(), "loginAt", func(key string) bool { return query.Sort[key] != "" })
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
