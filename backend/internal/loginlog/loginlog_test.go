package loginlog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
)

const viewerID = "22222222-2222-2222-2222-222222222222"

type fakeRepo struct {
	last  ListParams
	calls int
}

func (f *fakeRepo) List(_ context.Context, p ListParams) (Page, error) {
	f.last, f.calls = p, f.calls+1
	return Page{Rows: []Row{{ID: 1, UserID: viewerID, Email: "a@b.com", LoginAt: "2026-11-25 06:30:00"}}, Total: 1, UnfilteredTotal: 3}, nil
}

func TestList(t *testing.T) {
	repo := &fakeRepo{}
	tokens := auth.NewTokenManager("test-secret-that-is-at-least-32-characters", time.Minute)
	h := NewHandler(repo)
	// 23:30 UTC on 24 Nov is already 25 Nov in Jakarta.
	h.now = func() time.Time { return time.Date(2026, 11, 24, 23, 30, 0, 0, time.UTC) }
	allowed := true
	mux := http.NewServeMux()
	h.Routes(mux, tokens.Middleware, func(path string) func(http.Handler) http.Handler {
		if path != PagePath {
			t.Fatalf("guarded by %q, want %q", path, PagePath)
		}
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !allowed {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	})
	get := func(query string, signedIn bool) (int, map[string]any) {
		req := httptest.NewRequest("GET", "/api/audit-trail/riwayat-login"+query, nil)
		if signedIn {
			tok, _, _ := tokens.Generate(viewerID, "a@b.com")
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	code, out := get("", true)
	want := ListParams{ViewerID: viewerID, From: "2026-10-27", To: "2026-11-25", Sort: "loginAt", Desc: true, Limit: 20}
	if code != http.StatusOK || repo.last != want || out["total"] != 1.0 || out["unfilteredTotal"] != 3.0 {
		t.Fatalf("defaults: %d %+v %v", code, repo.last, out)
	}

	code, _ = get("?from=2026-11-01&to=2026-11-02&q=+mega+&sort=email&dir=asc&page=3&size=50", true)
	want = ListParams{ViewerID: viewerID, From: "2026-11-01", To: "2026-11-02", Search: "mega", Sort: "email", Limit: 50, Offset: 100}
	if code != http.StatusOK || repo.last != want {
		t.Fatalf("params: %d %+v", code, repo.last)
	}

	if get("?sort=password_hash&size=999999", true); repo.last.Sort != "loginAt" || repo.last.Limit != MaxPageSize {
		t.Fatalf("unknown sort or size not corrected: %+v", repo.last)
	}

	calls := repo.calls
	for _, bad := range []string{"?from=2026-11-03&to=2026-11-02", "?from=x", "?to=2026-13-01"} {
		if code, _ := get(bad, true); code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", bad, code)
		}
	}
	if code, _ := get("", false); code != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", code)
	}
	allowed = false
	if code, _ := get("", true); code != http.StatusForbidden {
		t.Errorf("no menu: got %d, want 403", code)
	}
	if repo.calls != calls {
		t.Error("a refused request reached the repository")
	}
}
