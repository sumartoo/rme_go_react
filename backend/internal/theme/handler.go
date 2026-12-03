package theme

import (
	"errors"
	"net/http"
	"strings"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/branchauth"
	"github.com/example/be_jwt_golang/backend/internal/httpx"
)

// PagePath is Setting > Tampilan (065_default_branch_theme.sql).
const PagePath = "/setting/tampilan"

type Handler struct {
	repo Repository
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	// The caller's own look and default clinic: login only.
	mux.Handle("GET /api/me/theme", requireAuth(http.HandlerFunc(h.Mine)))
	mux.Handle("PUT /api/me/default-branch", requireAuth(http.HandlerFunc(h.SetDefault)))
	// Editing the looks of the caller's branches.
	guard := func(f http.HandlerFunc) http.Handler { return requireAuth(requireMenu(PagePath)(f)) }
	mux.Handle("GET /api/branch-themes", guard(h.List))
	mux.Handle("PUT /api/branch-themes/{kode}", guard(h.Save))
	mux.Handle("DELETE /api/branch-themes/{kode}", guard(h.Reset))
}

// mine answers GET /api/me/theme and PUT /api/me/default-branch.
type mine struct {
	Branches      []branchauth.Branch `json:"branches"`
	DefaultBranch *string             `json:"defaultBranch"` // nil: no branch
	Theme         *Theme              `json:"theme"`         // nil: default look
}

func (h *Handler) writeMine(w http.ResponseWriter, r *http.Request, userID string) {
	branches, stored, err := h.repo.Branches(r.Context(), userID)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	out := mine{Branches: branches}
	if kode := Resolve(branches, stored); kode != "" {
		out.DefaultBranch = &kode
		themes, err := h.repo.Themes(r.Context(), []string{kode})
		if err != nil {
			httpx.InternalError(w, err)
			return
		}
		if t, ok := themes[kode]; ok {
			out.Theme = &t
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Mine returns the caller's branches, their default clinic and its look.
func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.IdentityFrom(r.Context())
	h.writeMine(w, r, id.UserID)
}

// SetDefault changes the caller's default clinic to one of their branches.
func (h *Handler) SetDefault(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.IdentityFrom(r.Context())
	var in struct {
		Branch string `json:"branch"`
	}
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	kode := strings.ToUpper(strings.TrimSpace(in.Branch))
	branches, _, err := h.repo.Branches(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if !branchauth.Has(branches, kode) {
		httpx.WriteValidation(w, httpx.FieldErrors{"branch": "Pick one of your branches"})
		return
	}
	if err := h.repo.SetDefault(r.Context(), id.UserID, kode); err != nil {
		httpx.InternalError(w, err)
		return
	}
	h.writeMine(w, r, id.UserID)
}

// List returns the caller's branches with their looks.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.IdentityFrom(r.Context())
	branches, _, err := h.repo.Branches(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	themes, err := h.repo.Themes(r.Context(), branchauth.Codes(branches))
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	out := make([]BranchTheme, len(branches))
	for i, b := range branches {
		out[i] = BranchTheme{Kode: b.Kode, Nama: b.Nama}
		if t, ok := themes[b.Kode]; ok {
			out[i].Theme = &t
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"branches": out})
}

// ownBranch returns the path's branch code when it is one of the caller's,
// else writes 404: the looks of other clinics are not even acknowledged.
func (h *Handler) ownBranch(w http.ResponseWriter, r *http.Request) (string, auth.Identity, bool) {
	id, _ := auth.IdentityFrom(r.Context())
	kode := strings.ToUpper(r.PathValue("kode"))
	branches, _, err := h.repo.Branches(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return "", id, false
	}
	if !branchauth.Has(branches, kode) {
		httpx.WriteError(w, http.StatusNotFound, "branch not found")
		return "", id, false
	}
	return kode, id, true
}

// Save sets the look of one of the caller's branches.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	kode, id, ok := h.ownBranch(w, r)
	if !ok {
		return
	}
	var in Input
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if errs := in.Validate(); len(errs) > 0 {
		httpx.WriteValidation(w, errs)
		return
	}
	t, err := h.repo.Save(r.Context(), kode, Theme{
		DisplayName: in.DisplayName, PrimaryColor: in.PrimaryColor, AccentColor: in.AccentColor,
		SidebarBg: in.SidebarBg, SidebarText: in.SidebarText, Logo: in.Logo, UpdatedBy: id.Email,
	})
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

// Reset brings one of the caller's branches back to the default look.
func (h *Handler) Reset(w http.ResponseWriter, r *http.Request) {
	kode, _, ok := h.ownBranch(w, r)
	if !ok {
		return
	}
	if err := h.repo.Delete(r.Context(), kode); err != nil && !errors.Is(err, ErrNotFound) {
		httpx.InternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
