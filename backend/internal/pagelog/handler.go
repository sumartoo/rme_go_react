package pagelog

import (
	"context"
	"net/http"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/httpx"
	"github.com/example/be_jwt_golang/backend/internal/loginlog"
)

// PagePath is the menu item that grants access to the list
// (seeded by 069_user_page_logs.sql).
const PagePath = "/audit-trail/riwayat-open-page"

// maxPath is far above any real page's path.
const maxPath = 200

// TitlesFunc returns the menu and submenu titles of a page the caller's role
// can open; ok is false for any other path (menu.Handler.Titles).
type TitlesFunc func(ctx context.Context, path string) (menu, subMenu string, ok bool, err error)

type Handler struct {
	repo   Repository
	titles TitlesFunc
	now    func() time.Time
}

func NewHandler(repo Repository, titles TitlesFunc) *Handler {
	return &Handler{repo: repo, titles: titles, now: time.Now}
}

// Routes registers recording for every signed-in user, and the list for roles
// that can open PagePath. Nothing in the API changes or deletes the log.
func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	mux.Handle("POST /api/page-views", requireAuth(http.HandlerFunc(h.Record)))
	mux.Handle("GET /api/audit-trail/riwayat-open-page", requireAuth(requireMenu(PagePath)(http.HandlerFunc(h.List))))
}

// Record stores that the caller opened a page. Only the path comes from the
// client; the user, the time and the titles are the server's.
func (h *Handler) Record(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Path == "" || len(req.Path) > maxPath {
		httpx.WriteValidation(w, httpx.FieldErrors{"path": "Path is required (at most 200 characters)"})
		return
	}
	menu, sub, ok, err := h.titles(r.Context(), req.Path)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, http.StatusForbidden, "your role cannot access this page")
		return
	}
	id, _ := auth.IdentityFrom(r.Context())
	if err := h.repo.Record(r.Context(), Entry{UserID: id.UserID, Path: req.Path, Menu: menu, SubMenu: sub}); err != nil {
		httpx.InternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// List returns one page of opened pages the caller may see, newest first.
//
// Query: see loginlog.ParseListParams; q searches email, user id, menu, submenu
// and path; sort is openedAt, email, menu, subMenu or path.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := loginlog.ParseListParams(w, r, h.now(), "openedAt", func(key string) bool { return sortColumns[key] != "" })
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
