package pagelog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/loginlog"
)

const userID = "22222222-2222-2222-2222-222222222222"

type fakeRepo struct {
	entries []Entry
	last    loginlog.ListParams
	lists   int
}

func (f *fakeRepo) Record(_ context.Context, e Entry) error {
	f.entries = append(f.entries, e)
	return nil
}

func (f *fakeRepo) List(_ context.Context, p loginlog.ListParams) (Page, error) {
	f.last, f.lists = p, f.lists+1
	return Page{Rows: []Row{}}, nil
}

func TestPageLog(t *testing.T) {
	repo := &fakeRepo{}
	tokens := auth.NewTokenManager("test-secret-that-is-at-least-32-characters", time.Minute)
	h := NewHandler(repo, func(_ context.Context, path string) (string, string, bool, error) {
		return "Management", "User", path == "/management/user", nil
	})
	h.now = func() time.Time { return time.Date(2026, 12, 3, 23, 30, 0, 0, time.UTC) } // 4 Dec in Jakarta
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
	do := func(method, url, body string, signedIn bool) int {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		if signedIn {
			tok, _, _ := tokens.Generate(userID, "a@b.com")
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	for _, c := range []struct {
		body     string
		signedIn bool
		want     int
	}{
		{`{"path":"/management/user"}`, false, http.StatusUnauthorized},
		{`{"path":"/management/role"}`, true, http.StatusForbidden},
		{`{"path":""}`, true, http.StatusBadRequest},
		{`{"path":"/` + strings.Repeat("x", maxPath) + `"}`, true, http.StatusBadRequest},
		{`nope`, true, http.StatusBadRequest},
	} {
		if code := do("POST", "/api/page-views", c.body, c.signedIn); code != c.want {
			t.Errorf("%.40s: got %d, want %d", c.body, code, c.want)
		}
	}
	if len(repo.entries) != 0 {
		t.Fatalf("refused requests were recorded: %+v", repo.entries)
	}
	// Recording does not need access to the list, and ignores a user or title sent by the client.
	if code := do("POST", "/api/page-views", `{"path":"/management/user","userId":"x","menu":"y"}`, true); code != http.StatusNoContent {
		t.Fatalf("record: %d", code)
	}
	if want := (Entry{UserID: userID, Path: "/management/user", Menu: "Management", SubMenu: "User"}); len(repo.entries) != 1 || repo.entries[0] != want {
		t.Fatalf("recorded %+v, want %+v", repo.entries, want)
	}

	const list = "/api/audit-trail/riwayat-open-page"
	if code := do("GET", list, "", true); code != http.StatusForbidden || repo.lists != 0 {
		t.Fatalf("list without the menu: %d", code)
	}
	allowed = true
	want := loginlog.ListParams{ViewerID: userID, From: "2026-11-05", To: "2026-12-04", Sort: "openedAt", Desc: true, Limit: 20}
	if code := do("GET", list+"?sort=loginAt&dir=asc", "", true); code != http.StatusOK || repo.last != want {
		t.Fatalf("list: %d %+v", code, repo.last)
	}
	want.Sort, want.Desc, want.Search = "menu", false, "user"
	if code := do("GET", list+"?sort=menu&dir=asc&q=user", "", true); code != http.StatusOK || repo.last != want {
		t.Fatalf("list sorted: %d %+v", code, repo.last)
	}
}
