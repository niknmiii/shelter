package repo

import (
	"context"
	"errors"
	"shelter/internal/domain"

	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repo) CreateUser(ctx context.Context, u domain.User) error {
	_, err := r.Db.ExecContext(ctx,
		"INSERT INTO users (username, password_hash, role) VALUES ($1, $2, $3)",
		u.Username, u.PasswordHash, u.Role,
	)
	return err
}

func (r *Repo) GetUserByUsername(ctx context.Context, username string) (domain.User, error) {
	var u domain.User
	err := r.Db.QueryRowContext(ctx,
		"SELECT id, username, password_hash, role FROM users WHERE username = $1",
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role)
	return u, err
}

func (r *Repo) GetPets(ctx context.Context) ([]domain.Pet, error) {
	rows, err := r.Db.QueryContext(ctx,
		"SELECT id, name, species, description, status FROM pets ORDER BY id DESC",
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var pets []domain.Pet
	for rows.Next() {
		var p domain.Pet
		if err := rows.Scan(&p.ID, &p.Name, &p.Species, &p.Description, &p.Status); err != nil {
			return nil, err
		}
		pets = append(pets, p)
	}
	return pets, rows.Err()
}

func (r *Repo) CreatePet(ctx context.Context, p domain.Pet) error {
	_, err := r.Db.ExecContext(ctx,
		"INSERT INTO pets (name, species, description, status) VALUES ($1, $2, $3, 'available')",
		p.Name, p.Species, p.Description,
	)
	return err
}

func (r *Repo) DeletePet(ctx context.Context, id int) error {
	_, err := r.Db.ExecContext(ctx, "DELETE FROM pets WHERE id = $1", id)
	return err
}

var ErrDuplicateRequest = errors.New("заявка на этого питомца уже подана")

func (r *Repo) CreateRequest(ctx context.Context, userID, petID int) error {
	_, err := r.Db.ExecContext(ctx,
		"INSERT INTO requests (user_id, pet_id, status) VALUES ($1, $2, 'pending')",
		userID, petID,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicateRequest
		}
		return err
	}
	return nil
}
