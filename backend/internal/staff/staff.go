// Package staff lets Owners and Admins manage the staff of their own branches
// (menu "Staf", /staf). The rules, all enforced here:
//
//   - the caller sees only users mapped to at least one of the caller's branches
//     (refbranchauth), and only those branches of theirs;
//   - the caller gives only roles ranked below their own (roles.level: a higher
//     number is a lower rank), and changes only users ranked below them;
//   - branch changes touch only the caller's branches: a staff member's
//     mappings to other branches are kept.
package staff

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already registered")
)

// Caller is the signed-in user managing staff.
type Caller struct {
	// Level of the caller's role; nil when the role has no level (made in the app).
	Level    *int
	Branches []Branch
}

// Branch is a branch the caller is mapped to.
type Branch struct {
	Kode string `json:"kode"`
	Nama string `json:"nama"`
}

// RoleOption is a role the caller may give.
type RoleOption struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"level"`
}

// Member is a staff member as the caller sees them.
type Member struct {
	ID       string  `json:"id"`
	Email    string  `json:"email"`
	RoleID   *int    `json:"roleId"`
	RoleName *string `json:"roleName"`
	Level    *int    `json:"-"`
	// Branches are the member's branches among the caller's branches.
	Branches []string `json:"branches"`
	// DefaultBranch is the member's default clinic when it is one of the
	// caller's branches, else nil.
	DefaultBranch *string `json:"defaultBranch"`
	// Editable: ranked below the caller (or without a role) and not the caller.
	Editable bool `json:"editable"`
}

// NewMember is a staff account to create.
type NewMember struct {
	Email        string
	PasswordHash string
	RoleID       int
	Branches     []string
	// DefaultBranch is one of Branches.
	DefaultBranch string
}

// Change updates a member. Branches replaces the member's branches within
// Scope (the caller's branches); PasswordHash "" keeps the password.
// DefaultBranch, one of Branches, becomes their default clinic; "" keeps it,
// unless it was one of the caller's branches that is taken away.
type Change struct {
	RoleID        int
	Branches      []string
	Scope         []string
	PasswordHash  string
	DefaultBranch string
}

type Repository interface {
	Caller(ctx context.Context, userID string) (Caller, error)
	// AssignableRoles returns the roles ranked below level, highest rank first.
	AssignableRoles(ctx context.Context, level int) ([]RoleOption, error)
	// List returns the users mapped to any of scope, with only those branches.
	List(ctx context.Context, scope []string) ([]Member, error)
	// Get returns one user with their branches within scope (ErrNotFound if none).
	Get(ctx context.Context, userID string, scope []string) (Member, error)
	Create(ctx context.Context, m NewMember) (Member, error)
	Update(ctx context.Context, userID string, c Change) error
	// Unmap removes the user's branches within scope.
	Unmap(ctx context.Context, userID string, scope []string) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (p *PostgresRepository) Caller(ctx context.Context, userID string) (Caller, error) {
	var c Caller
	err := p.pool.QueryRow(ctx,
		`SELECT r.level FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.id = $1`, userID,
	).Scan(&c.Level)
	if errors.Is(err, pgx.ErrNoRows) {
		return Caller{}, ErrNotFound
	}
	if err != nil {
		return Caller{}, err
	}
	rows, err := p.pool.Query(ctx,
		`SELECT b.kode, COALESCE(b.nama, '')
		 FROM refbranchauth a JOIN refbranch b ON b.kode = a.branch
		 WHERE a.userid = $1 ORDER BY b.kode`, userID)
	if err != nil {
		return Caller{}, err
	}
	c.Branches, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Branch, error) {
		var b Branch
		err := r.Scan(&b.Kode, &b.Nama)
		return b, err
	})
	if c.Branches == nil {
		c.Branches = []Branch{}
	}
	return c, err
}

func (p *PostgresRepository) AssignableRoles(ctx context.Context, level int) ([]RoleOption, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, name, level FROM roles WHERE level > $1 ORDER BY level, name`, level)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (RoleOption, error) {
		var o RoleOption
		err := r.Scan(&o.ID, &o.Name, &o.Level)
		return o, err
	})
	if out == nil {
		out = []RoleOption{}
	}
	return out, err
}

const selectMembers = `
SELECT u.id::text, u.email, u.role_id, r.name, r.level,
       array_agg(a.branch ORDER BY a.branch),
       CASE WHEN u.default_branch = ANY($1) THEN u.default_branch END
FROM users u
JOIN refbranchauth a ON a.userid = u.id::text AND a.branch = ANY($1)
LEFT JOIN roles r ON r.id = u.role_id`

func scanMembers(rows pgx.Rows) ([]Member, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Member, error) {
		var m Member
		err := r.Scan(&m.ID, &m.Email, &m.RoleID, &m.RoleName, &m.Level, &m.Branches, &m.DefaultBranch)
		return m, err
	})
	if out == nil {
		out = []Member{}
	}
	return out, err
}

func (p *PostgresRepository) List(ctx context.Context, scope []string) ([]Member, error) {
	rows, err := p.pool.Query(ctx, selectMembers+`
		GROUP BY u.id, r.name, r.level
		ORDER BY r.level NULLS LAST, u.email`, scope)
	if err != nil {
		return nil, err
	}
	return scanMembers(rows)
}

func (p *PostgresRepository) Get(ctx context.Context, userID string, scope []string) (Member, error) {
	rows, err := p.pool.Query(ctx, selectMembers+`
		WHERE u.id = $2
		GROUP BY u.id, r.name, r.level`, scope, userID)
	if err != nil {
		return Member{}, err
	}
	list, err := scanMembers(rows)
	if err != nil {
		return Member{}, err
	}
	if len(list) == 0 {
		return Member{}, ErrNotFound
	}
	return list[0], nil
}

func (p *PostgresRepository) Create(ctx context.Context, m NewMember) (Member, error) {
	id := uuid.NewString()
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, email, password_hash, role_id, default_branch) VALUES ($1, $2, $3, $4, NULLIF($5, ''))`,
			id, m.Email, m.PasswordHash, m.RoleID, m.DefaultBranch,
		); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO refbranchauth (branch, userid) SELECT unnest($2::text[]), $1 ON CONFLICT DO NOTHING`,
			id, m.Branches)
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.TableName == "users" {
			return Member{}, ErrEmailTaken
		}
		return Member{}, err
	}
	return p.Get(ctx, id, m.Branches)
}

func (p *PostgresRepository) Update(ctx context.Context, userID string, c Change) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE users SET role_id = $2, password_hash = COALESCE(NULLIF($3, ''), password_hash) WHERE id = $1`,
			userID, c.RoleID, c.PasswordHash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		// Only the caller's branches change; others are kept.
		var drop []string
		for _, s := range c.Scope {
			if !slices.Contains(c.Branches, s) {
				drop = append(drop, s)
			}
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM refbranchauth WHERE userid = $1 AND branch = ANY($2)`, userID, drop); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO refbranchauth (branch, userid) SELECT unnest($2::text[]), $1 ON CONFLICT DO NOTHING`,
			userID, c.Branches); err != nil {
			return err
		}
		if c.DefaultBranch != "" {
			_, err = tx.Exec(ctx, `UPDATE users SET default_branch = $2 WHERE id = $1`, userID, c.DefaultBranch)
			return err
		}
		return resetDefault(ctx, tx, userID, drop)
	})
}

// resetDefault moves the user's default clinic to their first remaining
// branch when it was one of the dropped branches (or unset).
func resetDefault(ctx context.Context, tx pgx.Tx, userID string, dropped []string) error {
	_, err := tx.Exec(ctx, `
		UPDATE users SET default_branch = (SELECT min(branch) FROM refbranchauth WHERE userid = $1)
		WHERE id = $1 AND (default_branch IS NULL OR default_branch = ANY($2))`, userID, dropped)
	return err
}

func (p *PostgresRepository) Unmap(ctx context.Context, userID string, scope []string) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM refbranchauth WHERE userid = $1 AND branch = ANY($2)`, userID, scope); err != nil {
			return err
		}
		return resetDefault(ctx, tx, userID, scope)
	})
}
