package staff

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/httpx"
)

// PagePath is the "Staf" menu item (063_staf_menu.sql); its API follows it.
const PagePath = "/staf"

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt limit
)

type Handler struct {
	repo       Repository
	bcryptCost int
}

func NewHandler(repo Repository, bcryptCost int) *Handler {
	return &Handler{repo: repo, bcryptCost: bcryptCost}
}

func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	guard := func(f http.HandlerFunc) http.Handler { return requireAuth(requireMenu(PagePath)(f)) }
	mux.Handle("GET /api/staff", guard(h.List))
	mux.Handle("POST /api/staff", guard(h.Create))
	mux.Handle("PUT /api/staff/{id}", guard(h.Update))
	mux.Handle("DELETE /api/staff/{id}", guard(h.Remove))
}

// caller loads the signed-in user's level and branches. It writes the
// response and returns false when they cannot manage staff.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (string, int, []string, []Branch, bool) {
	id, _ := auth.IdentityFrom(r.Context())
	c, err := h.repo.Caller(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return "", 0, nil, nil, false
	}
	if c.Level == nil {
		httpx.WriteError(w, http.StatusForbidden, "your role has no level, so it cannot manage staff")
		return "", 0, nil, nil, false
	}
	codes := make([]string, len(c.Branches))
	for i, b := range c.Branches {
		codes[i] = b.Kode
	}
	return id.UserID, *c.Level, codes, c.Branches, true
}

// editable: not the caller, and without a role or ranked below the caller.
func editable(m Member, callerID string, level int) bool {
	return m.ID != callerID && (m.Level == nil || *m.Level > level)
}

// List returns the caller's staff plus the roles and branches they can give.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	callerID, level, scope, branches, ok := h.caller(w, r)
	if !ok {
		return
	}
	members, err := h.repo.List(r.Context(), scope)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	for i := range members {
		members[i].Editable = editable(members[i], callerID, level)
	}
	roles, err := h.repo.AssignableRoles(r.Context(), level)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"staff": members, "roles": roles, "branches": branches})
}

type input struct {
	Email    string   `json:"email"`
	Password string   `json:"password"`
	RoleID   int      `json:"roleId"`
	Branches []string `json:"branches"`
	// DefaultBranch: one of Branches. Optional: on create the first branch,
	// on update the member's current default is kept.
	DefaultBranch string `json:"defaultBranch"`
}

// validate checks the body against the caller's roles and branches. On create
// the email and password are required; on update the password is optional.
func (h *Handler) validate(r *http.Request, in *input, create bool, level int, scope []string) (httpx.FieldErrors, error) {
	errs := httpx.FieldErrors{}
	if create {
		in.Email = auth.NormalizeEmail(in.Email)
		switch {
		case in.Email == "":
			errs["email"] = "Email is required"
		case !auth.ValidEmail(in.Email):
			errs["email"] = "Email is not valid"
		}
	}
	switch n := len(in.Password); {
	case n == 0 && create:
		errs["password"] = "Password is required"
	case n == 0:
	case n < minPasswordLen:
		errs["password"] = "Password must be at least 8 characters"
	case n > maxPasswordLen:
		errs["password"] = "Password must be at most 72 characters"
	}

	roles, err := h.repo.AssignableRoles(r.Context(), level)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(roles, func(o RoleOption) bool { return o.ID == in.RoleID }) {
		errs["roleId"] = "Pick a role below your own"
	}

	seen := map[string]bool{}
	codes := []string{}
	for _, c := range in.Branches {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		if !slices.Contains(scope, c) {
			errs["branches"] = "You can only pick your own branches"
		}
		codes = append(codes, c)
	}
	slices.Sort(codes)
	in.Branches = codes
	if _, done := errs["branches"]; !done && len(codes) == 0 {
		errs["branches"] = "Pick at least one branch"
	}
	in.DefaultBranch = strings.ToUpper(strings.TrimSpace(in.DefaultBranch))
	switch {
	case in.DefaultBranch != "" && !slices.Contains(codes, in.DefaultBranch):
		errs["defaultBranch"] = "Pick one of the chosen branches"
	case in.DefaultBranch == "" && create && len(codes) > 0:
		in.DefaultBranch = codes[0]
	}
	return errs, nil
}

func (h *Handler) hash(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), h.bcryptCost)
	return string(b), err
}

// Create makes a new account with a role below the caller's, mapped to some of
// the caller's branches. An existing email is refused: accounts of other
// clinics are never taken over.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	callerID, level, scope, _, ok := h.caller(w, r)
	if !ok {
		return
	}
	var in input
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	errs, err := h.validate(r, &in, true, level, scope)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if len(errs) > 0 {
		httpx.WriteValidation(w, errs)
		return
	}
	hash, err := h.hash(in.Password)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	m, err := h.repo.Create(r.Context(), NewMember{Email: in.Email, PasswordHash: hash, RoleID: in.RoleID, Branches: in.Branches, DefaultBranch: in.DefaultBranch})
	if errors.Is(err, ErrEmailTaken) {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error": "email already registered", "errors": httpx.FieldErrors{"email": "Email is already registered"},
		})
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	m.Editable = editable(m, callerID, level)
	httpx.WriteJSON(w, http.StatusCreated, m)
}

// target loads a staff member the caller may change, or writes 404/403.
func (h *Handler) target(w http.ResponseWriter, r *http.Request, callerID string, level int, scope []string) (Member, bool) {
	userID := r.PathValue("id")
	if _, err := uuid.Parse(userID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "staff not found")
		return Member{}, false
	}
	m, err := h.repo.Get(r.Context(), userID, scope)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "staff not found")
		return Member{}, false
	}
	if err != nil {
		httpx.InternalError(w, err)
		return Member{}, false
	}
	if !editable(m, callerID, level) {
		httpx.WriteError(w, http.StatusForbidden, "you can only change staff ranked below you")
		return Member{}, false
	}
	return m, true
}

// Update changes a member's role, their branches among the caller's, and
// optionally resets their password.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	callerID, level, scope, _, ok := h.caller(w, r)
	if !ok {
		return
	}
	m, ok := h.target(w, r, callerID, level, scope)
	if !ok {
		return
	}
	var in input
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	errs, err := h.validate(r, &in, false, level, scope)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if len(errs) > 0 {
		httpx.WriteValidation(w, errs)
		return
	}
	hash, err := h.hash(in.Password)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if err := h.repo.Update(r.Context(), m.ID, Change{RoleID: in.RoleID, Branches: in.Branches, Scope: scope, PasswordHash: hash, DefaultBranch: in.DefaultBranch}); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "staff not found")
			return
		}
		httpx.InternalError(w, err)
		return
	}
	updated, err := h.repo.Get(r.Context(), m.ID, scope)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	updated.Editable = editable(updated, callerID, level)
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// Remove takes the member off the caller's branches. The account stays, with
// any branches of other clinics.
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	callerID, level, scope, _, ok := h.caller(w, r)
	if !ok {
		return
	}
	m, ok := h.target(w, r, callerID, level, scope)
	if !ok {
		return
	}
	if err := h.repo.Unmap(r.Context(), m.ID, scope); err != nil {
		httpx.InternalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
