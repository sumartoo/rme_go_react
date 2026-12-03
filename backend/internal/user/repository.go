package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrEmailTaken  = errors.New("email already registered")
	ErrBranchTaken = errors.New("branch code already used")
	ErrNotFound    = errors.New("user not found")
)

// ClientRole is the role a self-registered client (clinic owner) gets (migration 062).
const ClientRole = "Owner"

type User struct {
	ID           string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// NewClient is a client signing up: their login and their clinic (a new branch).
type NewClient struct {
	Email        string
	PasswordHash string
	BranchCode   string
	BranchName   string
	JenisKlinik  string // branch.JenisUtama or branch.JenisPratama
}

type Repository interface {
	// CreateClient creates, in one transaction, the branch (refbranch), the
	// user with the ClientRole, and the user's mapping to that branch only
	// (refbranchauth). It returns ErrEmailTaken or ErrBranchTaken on conflict.
	CreateClient(ctx context.Context, c NewClient) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreateClient(ctx context.Context, c NewClient) (User, error) {
	u := User{ID: uuid.NewString(), Email: c.Email, PasswordHash: c.PasswordHash}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var roleID int
		err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE name = $1`, ClientRole).Scan(&roleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("role %q not found (migration 062 not applied?)", ClientRole)
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (id, email, password_hash, role_id) VALUES ($1, $2, $3, $4) RETURNING created_at`,
			u.ID, u.Email, u.PasswordHash, roleID,
		).Scan(&u.CreatedAt); err != nil {
			return err
		}
		// isinternal 0: a client's clinic, not one of our own.
		if _, err := tx.Exec(ctx,
			`INSERT INTO refbranch (kode, nama, isactive, isinternal, jenis_klinik) VALUES ($1, $2, 1, 0, $3)`,
			c.BranchCode, c.BranchName, c.JenisKlinik,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO refbranchauth (branch, userid) VALUES ($1, $2)`, c.BranchCode, u.ID); err != nil {
			return err
		}
		// Their clinic is their default one, whose look the app uses (065).
		_, err = tx.Exec(ctx, `UPDATE users SET default_branch = $1 WHERE id = $2`, c.BranchCode, u.ID)
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.TableName == "refbranch" {
				return User{}, ErrBranchTaken
			}
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	return u, nil
}

func (r *PostgresRepository) GetByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE email = $1`, email,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}
