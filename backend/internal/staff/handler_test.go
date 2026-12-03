package staff

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/example/be_jwt_golang/backend/internal/auth"
)

// UUIDs, as the handler checks the path id.
const (
	ownerID   = "00000000-0000-0000-0000-000000000001" // Owner of KMX
	adminID   = "00000000-0000-0000-0000-000000000002" // Admin of KMX
	nurseID   = "00000000-0000-0000-0000-000000000003" // Perawat of KMX and OTH
	otherID   = "00000000-0000-0000-0000-000000000004" // CS of OTH only
	ownerBID  = "00000000-0000-0000-0000-000000000005" // Owner of KMX too
	noLevelID = "00000000-0000-0000-0000-000000000006" // custom role without level
)

var roleLevels = map[int]*int{1: ptr(1), 2: ptr(2), 3: ptr(3), 4: ptr(4), 5: ptr(5), 9: nil}
var roleNames = map[int]string{1: "Superadmin", 2: "Owner", 3: "Admin", 4: "CS", 5: "Perawat", 9: "Custom"}

func ptr(i int) *int { return &i }

type fakeUser struct {
	email    string
	role     int
	hash     string
	branches []string
	def      string
}

type fakeRepo struct{ users map[string]*fakeUser }

func newRepo() *fakeRepo {
	return &fakeRepo{users: map[string]*fakeUser{
		ownerID:   {email: "owner@x.com", role: 2, branches: []string{"KMX"}},
		adminID:   {email: "admin@x.com", role: 3, branches: []string{"KMX"}},
		nurseID:   {email: "nurse@x.com", role: 5, branches: []string{"KMX", "OTH"}},
		otherID:   {email: "cs@oth.com", role: 4, branches: []string{"OTH"}},
		ownerBID:  {email: "owner2@x.com", role: 2, branches: []string{"KMX"}},
		noLevelID: {email: "custom@x.com", role: 9, branches: []string{"KMX"}},
	}}
}

func (f *fakeRepo) Caller(_ context.Context, id string) (Caller, error) {
	u, ok := f.users[id]
	if !ok {
		return Caller{}, ErrNotFound
	}
	c := Caller{Level: roleLevels[u.role], Branches: []Branch{}}
	for _, b := range u.branches {
		c.Branches = append(c.Branches, Branch{Kode: b, Nama: "Klinik " + b})
	}
	return c, nil
}

func (f *fakeRepo) AssignableRoles(_ context.Context, level int) ([]RoleOption, error) {
	out := []RoleOption{}
	for id, l := range roleLevels {
		if l != nil && *l > level {
			out = append(out, RoleOption{ID: id, Name: roleNames[id], Level: *l})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Level < out[j].Level })
	return out, nil
}

func (f *fakeRepo) member(id string, scope []string) (Member, bool) {
	u := f.users[id]
	m := Member{ID: id, Email: u.email, RoleID: ptr(u.role), Level: roleLevels[u.role]}
	name := roleNames[u.role]
	m.RoleName = &name
	if slices.Contains(scope, u.def) {
		m.DefaultBranch = &u.def
	}
	for _, b := range u.branches {
		if slices.Contains(scope, b) {
			m.Branches = append(m.Branches, b)
		}
	}
	return m, len(m.Branches) > 0
}

func (f *fakeRepo) List(_ context.Context, scope []string) ([]Member, error) {
	out := []Member{}
	for id := range f.users {
		if m, ok := f.member(id, scope); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeRepo) Get(_ context.Context, id string, scope []string) (Member, error) {
	if _, ok := f.users[id]; !ok {
		return Member{}, ErrNotFound
	}
	if m, ok := f.member(id, scope); ok {
		return m, nil
	}
	return Member{}, ErrNotFound
}

func (f *fakeRepo) Create(ctx context.Context, m NewMember) (Member, error) {
	for _, u := range f.users {
		if u.email == m.Email {
			return Member{}, ErrEmailTaken
		}
	}
	id := "00000000-0000-0000-0000-0000000001" + strconv.Itoa(10+len(f.users))
	f.users[id] = &fakeUser{email: m.Email, role: m.RoleID, hash: m.PasswordHash, branches: m.Branches, def: m.DefaultBranch}
	return f.Get(ctx, id, m.Branches)
}

func (f *fakeRepo) Update(_ context.Context, id string, c Change) error {
	u := f.users[id]
	u.role = c.RoleID
	if c.PasswordHash != "" {
		u.hash = c.PasswordHash
	}
	keep := []string{}
	for _, b := range u.branches {
		if !slices.Contains(c.Scope, b) {
			keep = append(keep, b)
		}
	}
	u.branches = append(keep, c.Branches...)
	if c.DefaultBranch != "" {
		u.def = c.DefaultBranch
	}
	return nil
}

func (f *fakeRepo) Unmap(_ context.Context, id string, scope []string) error {
	u := f.users[id]
	u.branches = slices.DeleteFunc(u.branches, func(b string) bool { return slices.Contains(scope, b) })
	return nil
}

type server struct {
	mux    *http.ServeMux
	tokens *auth.TokenManager
	repo   *fakeRepo
}

func newServer() *server {
	repo := newRepo()
	tokens := auth.NewTokenManager("test-secret-that-is-at-least-32-characters", time.Minute)
	mux := http.NewServeMux()
	allow := func(string) func(http.Handler) http.Handler { return func(h http.Handler) http.Handler { return h } }
	NewHandler(repo, bcrypt.MinCost).Routes(mux, tokens.Middleware, allow)
	return &server{mux: mux, tokens: tokens, repo: repo}
}

func (s *server) do(t *testing.T, userID, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	tok, _, err := s.tokens.Generate(userID, "x@example.com")
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestListShowsOnlyOwnBranches(t *testing.T) {
	s := newServer()
	code, body := s.do(t, ownerID, "GET", "/api/staff", nil)
	if code != http.StatusOK {
		t.Fatalf("got %d %v", code, body)
	}
	editable := map[string]bool{}
	for _, raw := range body["staff"].([]any) {
		m := raw.(map[string]any)
		if m["email"] == "cs@oth.com" {
			t.Errorf("staff of another clinic is listed: %v", m)
		}
		if m["email"] == "nurse@x.com" && len(m["branches"].([]any)) != 1 {
			t.Errorf("nurse should show only KMX: %v", m["branches"])
		}
		editable[m["email"].(string)] = m["editable"].(bool)
	}
	want := map[string]bool{"owner@x.com": false, "owner2@x.com": false, "admin@x.com": true, "nurse@x.com": true, "custom@x.com": true}
	for e, v := range want {
		if editable[e] != v {
			t.Errorf("%s editable = %v, want %v", e, editable[e], v)
		}
	}
	// Owner (level 2) may give Admin, CS, Perawat: not Superadmin or Owner.
	roles := body["roles"].([]any)
	if len(roles) != 3 || roles[0].(map[string]any)["name"] != "Admin" {
		t.Errorf("roles: %v", roles)
	}
	if b := body["branches"].([]any); len(b) != 1 {
		t.Errorf("branches: %v", b)
	}
}

func TestCreateRules(t *testing.T) {
	s := newServer()
	base := map[string]any{"email": " New@X.com ", "password": "password1", "roleId": 5, "branches": []string{"kmx"}}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range base {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	cases := []struct {
		name  string
		user  string
		body  map[string]any
		field string
	}{
		{"role at own level", ownerID, with("roleId", 2), "roleId"},
		{"role above", adminID, with("roleId", 2), "roleId"},
		{"role without level", ownerID, with("roleId", 9), "roleId"},
		{"other clinic's branch", ownerID, with("branches", []string{"OTH"}), "branches"},
		{"no branch", ownerID, with("branches", []string{}), "branches"},
		{"short password", ownerID, with("password", "short"), "password"},
		{"bad email", ownerID, with("email", "nope"), "email"},
		{"default not among branches", ownerID, with("defaultBranch", "OTH"), "defaultBranch"},
	}
	for _, c := range cases {
		code, body := s.do(t, c.user, "POST", "/api/staff", c.body)
		errs, _ := body["errors"].(map[string]any)
		if code != http.StatusBadRequest || errs[c.field] == nil {
			t.Errorf("%s: got %d %v", c.name, code, body)
		}
	}

	code, body := s.do(t, adminID, "POST", "/api/staff", base)
	if code != http.StatusCreated || body["email"] != "new@x.com" || body["editable"] != true || body["defaultBranch"] != "KMX" {
		t.Fatalf("create: got %d %v", code, body)
	}
	// An account of another clinic is never taken over.
	code, body = s.do(t, ownerID, "POST", "/api/staff", with("email", "cs@oth.com"))
	if errs, _ := body["errors"].(map[string]any); code != http.StatusConflict || errs["email"] == nil {
		t.Errorf("existing email: got %d %v", code, body)
	}
}

func TestUpdateAndRemove(t *testing.T) {
	s := newServer()
	// Admin cannot change the Owner, nor themselves.
	for _, id := range []string{ownerID, adminID} {
		if code, _ := s.do(t, adminID, "PUT", "/api/staff/"+id, map[string]any{"roleId": 5, "branches": []string{"KMX"}}); code != http.StatusForbidden {
			t.Errorf("admin changing %s: got %d", id, code)
		}
	}
	// Staff of another clinic is not found.
	if code, _ := s.do(t, ownerID, "PUT", "/api/staff/"+otherID, map[string]any{"roleId": 4, "branches": []string{"KMX"}}); code != http.StatusNotFound {
		t.Errorf("other clinic: got %d", code)
	}

	// Owner makes the nurse a CS and resets the password; OTH stays mapped.
	code, body := s.do(t, ownerID, "PUT", "/api/staff/"+nurseID, map[string]any{"roleId": 4, "branches": []string{"KMX"}, "password": "newpass123"})
	if code != http.StatusOK || body["roleName"] != "CS" {
		t.Fatalf("update: got %d %v", code, body)
	}
	n := s.repo.users[nurseID]
	if !slices.Contains(n.branches, "OTH") || bcrypt.CompareHashAndPassword([]byte(n.hash), []byte("newpass123")) != nil {
		t.Errorf("nurse after update: %+v", n)
	}
	// Without a password the hash is kept.
	if code, _ := s.do(t, ownerID, "PUT", "/api/staff/"+nurseID, map[string]any{"roleId": 5, "branches": []string{"KMX"}}); code != http.StatusOK {
		t.Errorf("update without password: got %d", code)
	}
	if bcrypt.CompareHashAndPassword([]byte(n.hash), []byte("newpass123")) != nil {
		t.Error("password changed without being sent")
	}

	// Remove takes them off KMX only.
	if code, _ := s.do(t, ownerID, "DELETE", "/api/staff/"+nurseID, nil); code != http.StatusNoContent {
		t.Fatalf("remove: got %d", code)
	}
	if !slices.Equal(n.branches, []string{"OTH"}) {
		t.Errorf("nurse branches after remove: %v", n.branches)
	}
	if code, _ := s.do(t, ownerID, "DELETE", "/api/staff/"+nurseID, nil); code != http.StatusNotFound {
		t.Errorf("remove again: got %d", code)
	}
}

func TestRoleWithoutLevelCannotManage(t *testing.T) {
	s := newServer()
	if code, _ := s.do(t, noLevelID, "GET", "/api/staff", nil); code != http.StatusForbidden {
		t.Errorf("got %d, want 403", code)
	}
}
