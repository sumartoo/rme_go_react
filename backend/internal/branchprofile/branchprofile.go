// Package branchprofile lets Owners set the contact of their own branches
// (Setting > Profil Klinik): alamat, No HP, No WA, contact person, email and
// website. The branch's code, name and other settings stay with Management >
// Cabang.
package branchprofile

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/be_jwt_golang/backend/internal/auth"
	"github.com/example/be_jwt_golang/backend/internal/branch"
	"github.com/example/be_jwt_golang/backend/internal/branchauth"
	"github.com/example/be_jwt_golang/backend/internal/httpx"
)

// PagePath is Setting > Profil Klinik (066_branch_contact.sql).
const PagePath = "/setting/profil-klinik"

var ErrNotFound = errors.New("branch not found")

// Profile is one of the caller's branches with its contact.
type Profile struct {
	Kode        string `json:"kode"`
	Nama        string `json:"nama"`
	JenisKlinik string `json:"jenisKlinik"`
	branch.Contact
}

type Repository interface {
	// MyBranches returns the codes of the user's branches (refbranchauth).
	MyBranches(ctx context.Context, userID string) ([]string, error)
	List(ctx context.Context, kodes []string) ([]Profile, error)
	Save(ctx context.Context, kode string, c branch.Contact) (Profile, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (p *PostgresRepository) MyBranches(ctx context.Context, userID string) ([]string, error) {
	list, err := branchauth.ForUser(ctx, p.pool, userID)
	return branchauth.Codes(list), err
}

const columns = `kode, COALESCE(nama, ''), jenis_klinik, COALESCE(alamat, ''), COALESCE(telp, ''),
	COALESCE(no_wa, ''), COALESCE(contact_person, ''), COALESCE(email, ''), COALESCE(website, '')`

func scan(r pgx.Row) (Profile, error) {
	var p Profile
	err := r.Scan(&p.Kode, &p.Nama, &p.JenisKlinik, &p.Alamat, &p.Telp, &p.NoWA, &p.ContactPerson, &p.Email, &p.Website)
	return p, err
}

func (p *PostgresRepository) List(ctx context.Context, kodes []string) ([]Profile, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+columns+` FROM refbranch WHERE kode = ANY($1) ORDER BY kode`, kodes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		pr, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// Save stores the contact; empty values become NULL, like the lab data.
func (p *PostgresRepository) Save(ctx context.Context, kode string, c branch.Contact) (Profile, error) {
	pr, err := scan(p.pool.QueryRow(ctx, `
		UPDATE refbranch SET alamat = NULLIF($2, ''), telp = NULLIF($3, ''), no_wa = NULLIF($4, ''),
		       contact_person = NULLIF($5, ''), email = NULLIF($6, ''), website = NULLIF($7, '')
		WHERE kode = $1
		RETURNING `+columns,
		kode, c.Alamat, c.Telp, c.NoWA, c.ContactPerson, c.Email, c.Website))
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrNotFound
	}
	return pr, err
}

type Handler struct {
	repo Repository
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler, requireMenu func(string) func(http.Handler) http.Handler) {
	guard := func(f http.HandlerFunc) http.Handler { return requireAuth(requireMenu(PagePath)(f)) }
	mux.Handle("GET /api/branch-profiles", guard(h.List))
	mux.Handle("PUT /api/branch-profiles/{kode}", guard(h.Save))
}

// List returns the contact of each of the caller's branches.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.IdentityFrom(r.Context())
	kodes, err := h.repo.MyBranches(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	list, err := h.repo.List(r.Context(), kodes)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"branches": list})
}

// Save sets the contact of one of the caller's branches; others get 404.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.IdentityFrom(r.Context())
	kode := strings.ToUpper(r.PathValue("kode"))
	kodes, err := h.repo.MyBranches(r.Context(), id.UserID)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	found := false
	for _, k := range kodes {
		found = found || k == kode
	}
	if !found {
		httpx.WriteError(w, http.StatusNotFound, "branch not found")
		return
	}
	var c branch.Contact
	if !httpx.DecodeJSON(w, r, &c) {
		return
	}
	errs := httpx.FieldErrors{}
	c.NormalizeContact(errs)
	if len(errs) > 0 {
		httpx.WriteValidation(w, errs)
		return
	}
	pr, err := h.repo.Save(r.Context(), kode, c)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "branch not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, pr)
}
