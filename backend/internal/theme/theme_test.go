package theme

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/branchauth"
)

const (
	ownerID = "owner" // KMX, default unset
	multiID = "multi" // CTM and KMX, default KMX
	staleID = "stale" // KMX only, default OTH (no longer theirs)
	loneID  = "lone"  // no branch
)

type fakeRepo struct {
	branches map[string][]string
	defaults map[string]string
	themes   map[string]Theme
}

func newRepo() *fakeRepo {
	return &fakeRepo{
		branches: map[string][]string{ownerID: {"KMX"}, multiID: {"CTM", "KMX"}, staleID: {"KMX"}, loneID: {}},
		defaults: map[string]string{multiID: "KMX", staleID: "OTH"},
		themes:   map[string]Theme{"OTH": {PrimaryColor: "#000000"}},
	}
}

func (f *fakeRepo) Branches(_ context.Context, userID string) ([]branchauth.Branch, string, error) {
	out := []branchauth.Branch{}
	for _, k := range f.branches[userID] {
		out = append(out, branchauth.Branch{Kode: k, Nama: "Klinik " + k})
	}
	return out, f.defaults[userID], nil
}

func (f *fakeRepo) SetDefault(_ context.Context, userID, kode string) error {
	f.defaults[userID] = kode
	return nil
}

func (f *fakeRepo) Themes(_ context.Context, kodes []string) (map[string]Theme, error) {
	out := map[string]Theme{}
	for k, t := range f.themes {
		if slices.Contains(kodes, k) {
			out[k] = t
		}
	}
	return out, nil
}

func (f *fakeRepo) Save(_ context.Context, kode string, t Theme) (Theme, error) {
	f.themes[kode] = t
	return t, nil
}

func (f *fakeRepo) Delete(_ context.Context, kode string) error {
	delete(f.themes, kode)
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
	NewHandler(repo).Routes(mux, tokens.Middleware, allow)
	return &server{mux: mux, tokens: tokens, repo: repo}
}

func (s *server) do(t *testing.T, userID, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	tok, _, err := s.tokens.Generate(userID, userID+"@x.com")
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

func valid() map[string]any {
	return map[string]any{"displayName": " Klinik Sehat ", "primaryColor": "#2F6FDE", "accentColor": "#0f8a7e", "sidebarBg": "#f1f2f4", "sidebarText": "#3b4148"}
}

func TestMineResolvesDefault(t *testing.T) {
	s := newServer()
	cases := map[string]any{ownerID: "KMX", multiID: "KMX", staleID: "KMX", loneID: nil}
	for user, want := range cases {
		code, body := s.do(t, user, "GET", "/api/me/theme", nil)
		if code != http.StatusOK || body["defaultBranch"] != want || body["theme"] != nil {
			t.Errorf("%s: got %d %v, want default %v", user, code, body, want)
		}
	}
}

func TestSetDefault(t *testing.T) {
	s := newServer()
	if code, body := s.do(t, multiID, "PUT", "/api/me/default-branch", map[string]any{"branch": "ctm"}); code != http.StatusOK || body["defaultBranch"] != "CTM" {
		t.Errorf("own branch: got %d %v", code, body)
	}
	if code, _ := s.do(t, multiID, "PUT", "/api/me/default-branch", map[string]any{"branch": "OTH"}); code != http.StatusBadRequest {
		t.Errorf("other clinic: got %d", code)
	}
	if s.repo.defaults[multiID] != "CTM" {
		t.Errorf("default = %q", s.repo.defaults[multiID])
	}
}

func TestSaveAndReset(t *testing.T) {
	s := newServer()
	code, body := s.do(t, ownerID, "PUT", "/api/branch-themes/kmx", valid())
	if code != http.StatusOK || body["primaryColor"] != "#2f6fde" || body["displayName"] != "Klinik Sehat" || body["updatedBy"] != "owner@x.com" {
		t.Fatalf("save: got %d %v", code, body)
	}
	// Their staff now get it.
	if _, body := s.do(t, multiID, "GET", "/api/me/theme", nil); body["theme"] == nil {
		t.Error("theme of the default clinic not returned")
	}
	// Another clinic's look is not theirs to change, nor to see.
	if code, _ := s.do(t, ownerID, "PUT", "/api/branch-themes/OTH", valid()); code != http.StatusNotFound {
		t.Errorf("other clinic: got %d", code)
	}
	_, body = s.do(t, ownerID, "GET", "/api/branch-themes", nil)
	if list := body["branches"].([]any); len(list) != 1 || list[0].(map[string]any)["theme"] == nil {
		t.Errorf("list: %v", list)
	}
	if code, _ := s.do(t, ownerID, "DELETE", "/api/branch-themes/KMX", nil); code != http.StatusNoContent {
		t.Errorf("reset: got %d", code)
	}
	if _, ok := s.repo.themes["KMX"]; ok {
		t.Error("theme not removed")
	}
}

func TestValidate(t *testing.T) {
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nrest"))
	cases := []struct {
		name, field string
		value       any
	}{
		{"bad color", "primaryColor", "blue"},
		{"light primary", "primaryColor", "#ffff00"},
		{"light accent", "accentColor", "#a0e0d0"},
		{"menu text on sidebar", "sidebarText", "#e4e6e9"},
		{"svg logo", "logo", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>"))},
		{"not really png", "logo", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html>"))},
		{"big logo", "logo", "data:image/png;base64," + base64.StdEncoding.EncodeToString(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, MaxLogoBytes)...))},
		{"long name", "displayName", strings.Repeat("a", 51)},
	}
	for _, c := range cases {
		m := valid()
		m[c.field] = c.value
		raw, _ := json.Marshal(m)
		var in Input
		_ = json.Unmarshal(raw, &in)
		in.Normalize()
		if errs := in.Validate(); errs[c.field] == "" {
			t.Errorf("%s: no error on %s (%v)", c.name, c.field, errs)
		}
	}
	m := valid()
	m["logo"] = png
	raw, _ := json.Marshal(m)
	var in Input
	_ = json.Unmarshal(raw, &in)
	in.Normalize()
	if errs := in.Validate(); len(errs) > 0 {
		t.Errorf("valid input: %v", errs)
	}
}
