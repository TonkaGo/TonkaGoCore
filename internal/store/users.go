package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/patina-cms/patina/internal/store/sqlc"
)

// User is a user row mapped into the domain.
type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	Language     string
	IsAdmin      bool
	Active       bool
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewUser holds the fields required to create a user.
type NewUser struct {
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	IsAdmin      bool
}

// Users provides user persistence.
type Users struct {
	queries *sqlc.Queries
}

func NewUsers(queries *sqlc.Queries) *Users {
	return &Users{queries: queries}
}

// Create inserts a user and returns the stored row.
func (r *Users) Create(ctx context.Context, user NewUser) (User, error) {
	row, err := r.queries.CreateUser(ctx, sqlc.CreateUserParams{
		Username:     user.Username,
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		DisplayName:  user.DisplayName,
		IsAdmin:      user.IsAdmin,
	})
	if err != nil {
		return User{}, mapError(err)
	}
	return mapUser(row), nil
}

// FindByID returns nil when no user has that primary key.
func (r *Users) FindByID(ctx context.Context, id int64) (*User, error) {
	row, err := r.queries.FindUserByID(ctx, id)
	if err != nil {
		if mapError(err) == ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapUser(row)
	return &mapped, nil
}

// FindByUsername returns nil when no user has that username.
func (r *Users) FindByUsername(ctx context.Context, username string) (*User, error) {
	row, err := r.queries.FindUserByUsername(ctx, username)
	if err != nil {
		if mapError(err) == ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapUser(row)
	return &mapped, nil
}

// List returns all users ordered by username.
func (r *Users) List(ctx context.Context) ([]User, error) {
	rows, err := r.queries.ListUsers(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	users := make([]User, 0, len(rows))
	for _, row := range rows {
		users = append(users, mapUser(row))
	}
	return users, nil
}

// UpdatePassword replaces a user's password hash; ErrNotFound when the user
// is missing.
func (r *Users) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	affected, err := r.queries.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           id,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordLogin stores the time of a successful login; ErrNotFound when the
// user is missing.
func (r *Users) RecordLogin(ctx context.Context, id int64) error {
	affected, err := r.queries.RecordUserLogin(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func mapTimestamp(value pgtype.Timestamptz) time.Time {
	return value.Time
}

func mapUser(row sqlc.User) User {
	var lastLogin *time.Time
	if row.LastLoginAt.Valid {
		timeValue := row.LastLoginAt.Time
		lastLogin = &timeValue
	}
	return User{
		ID:           row.ID,
		Username:     row.Username,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		DisplayName:  row.DisplayName,
		Language:     row.Language,
		IsAdmin:      row.IsAdmin,
		Active:       row.Active,
		LastLoginAt:  lastLogin,
		CreatedAt:    mapTimestamp(row.CreatedAt),
		UpdatedAt:    mapTimestamp(row.UpdatedAt),
	}
}
