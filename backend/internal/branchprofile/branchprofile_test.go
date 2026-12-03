package branchprofile

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/branch"
)

type fakeRepo struct {
	mine     map[string][]string
	profiles map[string]Profile
}

func (f *fakeRepo) MyBranches(_ context.Context, userID string) ([]string, error) {
	return f.mine[userID], nil
}

func (f *fakeRepo) List(_ context.Context, kodes []string) ([]Profile, error) {
	out := []Profile{}
	for _, k := range kodes {
		out = append(out, f.profiles[k])
	}
	return out, nil
}

func (f *fakeRepo) Save(_ context.Context, kode string, c branch.Contact) (Profile, error) {
	p := f.profiles[kode]
	p.Contact = c
	f.profiles[kode] = p
	return p, nil
}

func setup() (*http.ServeMux, *auth.TokenManager, *fakeRepo) {
	repo := &fakeRepo{
		mine: map[string][]string{"owner": {"KMX"}},
		profiles: map[string]Profile{
			"KMX": {Kode: "KMX", Nama: "Klinik KMX"},
			"OTH": {Kode: "OTH", Nama: "Klinik Lain"},
		},
	}
	tokens := auth.NewTokenManager("test-secret-that-is-at-least-32-characters", time.Minute)
	mux := http.NewServeMux()
	allow := func(string) func(http.Handler) http.Handler { return func(h http.Handler) http.Handler { return h } }
	NewHandler(repo).Routes(mux, tokens.Middleware, allow)
	return mux, tokens, repo
}

func do(t *testing.T, mux *http.ServeMux, tokens *auth.TokenManager, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	tok, _, _ := tokens.Generate("owner", "owner@x.com")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestListOnlyOwnBranches(t *testing.T) {
	mux, tokens, _ := setup()
	code, body := do(t, mux, tokens, "GET", "/api/branch-profiles", nil)
	list, _ := body["branches"].([]any)
	if code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["kode"] != "KMX" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestSave(t *testing.T) {
	mux, tokens, repo := setup()
	in := map[string]any{
		"alamat": " Jl. Sehat 1 ", "telp": "021-555 1234", "noWa": "0812-3456-7890",
		"contactPerson": "Bu Ani", "email": "Info@Klinik.co.id", "website": "www.klinik.co.id",
	}
	code, body := do(t, mux, tokens, "PUT", "/api/branch-profiles/kmx", in)
	if code != http.StatusOK || body["noWa"] != "081234567890" || body["email"] != "info@klinik.co.id" ||
		body["website"] != "https://www.klinik.co.id" || body["alamat"] != "Jl. Sehat 1" || body["nama"] != "Klinik KMX" {
		t.Fatalf("save: got %d %v", code, body)
	}

	if code, _ := do(t, mux, tokens, "PUT", "/api/branch-profiles/OTH", in); code != http.StatusNotFound {
		t.Errorf("other clinic: got %d", code)
	}
	if repo.profiles["OTH"].Alamat != "" {
		t.Error("other clinic changed")
	}

	bad := map[string]string{"noWa": "12ab", "email": "x@", "website": "javascript:alert(1)", "telp": "hubungi kami"}
	for field, v := range bad {
		code, body := do(t, mux, tokens, "PUT", "/api/branch-profiles/KMX", map[string]any{field: v})
		errs, _ := body["errors"].(map[string]any)
		if code != http.StatusBadRequest || errs[field] == nil {
			t.Errorf("%s=%q: got %d %v", field, v, code, body)
		}
	}
	// Everything may be left empty.
	if code, _ := do(t, mux, tokens, "PUT", "/api/branch-profiles/KMX", map[string]any{}); code != http.StatusOK {
		t.Errorf("empty: got %d", code)
	}
}
