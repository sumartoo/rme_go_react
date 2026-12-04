package changelog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/loginlog"
)

const userID = "22222222-2222-2222-2222-222222222222"

type fakeRepo struct {
	last  loginlog.ListParams
	calls int
}

func (f *fakeRepo) List(_ context.Context, p loginlog.ListParams) (Page, error) {
	f.last, f.calls = p, f.calls+1
	return Page{Rows: []Row{}}, nil
}

func TestList(t *testing.T) {
	repo := &fakeRepo{}
	tokens := auth.NewTokenManager("test-secret-that-is-at-least-32-characters", time.Minute)
	h := NewHandler(repo)
	h.now = func() time.Time { return time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC) }
	allowed := false
	mux := http.NewServeMux()
	h.Routes(mux, tokens.Middleware, func(path string) func(http.Handler) http.Handler {
		if path != PagePath {
			t.Fatalf("guarded by %q", path)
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
	get := func(query string, signedIn bool) int {
		req := httptest.NewRequest("GET", "/api/audit-trail/change-data-log"+query, nil)
		if signedIn {
			tok, _, _ := tokens.Generate(userID, "a@b.com")
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := get("", false); code != http.StatusUnauthorized {
		t.Errorf("no token: %d", code)
	}
	if code := get("", true); code != http.StatusForbidden || repo.calls != 0 {
		t.Errorf("no menu: %d, %d calls", code, repo.calls)
	}
	allowed = true
	want := loginlog.ListParams{ViewerID: userID, From: "2026-11-05", To: "2026-12-04", Sort: "changedAt", Desc: true, Limit: 20}
	if code := get("?sort=old_value", true); code != http.StatusOK || repo.last != want {
		t.Errorf("defaults: %d %+v", code, repo.last)
	}
	want.Sort, want.Desc, want.Search = "table", false, "refobat"
	if code := get("?sort=table&dir=asc&q=refobat", true); code != http.StatusOK || repo.last != want {
		t.Errorf("params: %d %+v", code, repo.last)
	}
}
