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

var (
	ErrDuplicateRequest = errors.New("заявка на этого питомца уже подана")
	ErrPetNotAvailable  = errors.New("питомец недоступен для усыновления")
)

func (r *Repo) CreateRequest(ctx context.Context, userID, petID int) error {
	var status string
	err := r.Db.QueryRowContext(ctx, "SELECT status FROM pets WHERE id = $1", petID).Scan(&status)
	if err != nil {
		return err
	}

	if status != "available" {
		return ErrPetNotAvailable
	}

	_, err = r.Db.ExecContext(ctx,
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

func (r *Repo) GetRequestsByUser(ctx context.Context, userID int) ([]domain.AdoptionRequest, error) {
	rows, err := r.Db.QueryContext(ctx, `
		SELECT req.id, req.user_id, u.username, req.pet_id, p.name, req.status, req.reject_reason
		FROM requests req
		JOIN users u ON u.id = req.user_id
		JOIN pets p ON p.id = req.pet_id
		WHERE req.user_id = $1
		ORDER BY req.id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var list []domain.AdoptionRequest
	for rows.Next() {
		var item domain.AdoptionRequest
		if err := rows.Scan(&item.ID, &item.UserID, &item.Username, &item.PetID, &item.PetName, &item.Status, &item.RejectReason); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Repo) GetAllRequests(ctx context.Context) ([]domain.AdoptionRequest, error) {
	rows, err := r.Db.QueryContext(ctx, `
		SELECT req.id, req.user_id, u.username, req.pet_id, p.name, req.status, req.reject_reason
		FROM requests req
		JOIN users u ON u.id = req.user_id
		JOIN pets p ON p.id = req.pet_id
		ORDER BY req.id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var list []domain.AdoptionRequest
	for rows.Next() {
		var item domain.AdoptionRequest
		if err := rows.Scan(&item.ID, &item.UserID, &item.Username, &item.PetID, &item.PetName, &item.Status, &item.RejectReason); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Repo) UpdateRequestStatus(ctx context.Context, requestID int, status, rejectReason string) error {
	tx, err := r.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx,
		"UPDATE requests SET status = $1, reject_reason = $2 WHERE id = $3",
		status, rejectReason, requestID,
	)
	if err != nil {
		return err
	}

	if status == "approved" {
		_, err = tx.ExecContext(ctx, `
			UPDATE pets
			SET status = 'adopted'
			WHERE id = (SELECT pet_id FROM requests WHERE id = $1) 
		`, requestID)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
func (r *Repo) UpdatePet(ctx context.Context, p domain.Pet) error {
	_, err := r.Db.ExecContext(ctx,
		"UPDATE pets SET name = $1, species = $2, description = $3 WHERE id = $4",
		p.Name, p.Species, p.Description, p.ID,
	)
	return err
}

var ErrPetNotAvailableForWalk = errors.New("питомец недоступен для прогулки")

func (r *Repo) CreateWalk(ctx context.Context, userID, petID, slotID int) error {
	tx, err := r.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var petStatus string
	if err := tx.QueryRowContext(ctx, "SELECT status FROM pets WHERE id = $1", petID).Scan(&petStatus); err != nil {
		return err
	}
	if petStatus != "available" {
		return ErrPetNotAvailableForWalk
	}

	var (
		slotLabel string
		isBooked  bool
	)
	err = tx.QueryRowContext(ctx,
		"SELECT slot_label, is_booked FROM walk_slots WHERE id = $1 FOR UPDATE",
		slotID,
	).Scan(&slotLabel, &isBooked)
	if err != nil {
		return err
	}
	if isBooked {
		return ErrSlotAlreadyBooked
	}

	if _, err := tx.ExecContext(ctx, "UPDATE walk_slots SET is_booked = TRUE WHERE id = $1", slotID); err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO walks (user_id, pet_id, slot_id, walk_slot, status)
		VALUES ($1, $2, $3, $4, 'pending')
	`, userID, petID, slotID, slotLabel)
	if err != nil {
		return err
	}

	return tx.Commit()
}
func (r *Repo) GetWalksByUser(ctx context.Context, userID int) ([]domain.Walk, error) {
	rows, err := r.Db.QueryContext(ctx, `
		SELECT w.id, w.user_id, u.username, w.pet_id, p.name, w.walk_slot, w.status, w.reject_reason
		FROM walks w
		JOIN users u ON u.id = w.user_id
		JOIN pets p ON p.id = w.pet_id
		WHERE w.user_id = $1
		ORDER BY w.id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var list []domain.Walk
	for rows.Next() {
		var item domain.Walk
		if err := rows.Scan(&item.ID, &item.UserID, &item.Username, &item.PetID, &item.PetName, &item.WalkSlot, &item.Status, &item.RejectReason); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Repo) GetAllWalks(ctx context.Context) ([]domain.Walk, error) {
	rows, err := r.Db.QueryContext(ctx, `
		SELECT w.id, w.user_id, u.username, w.pet_id, p.name, w.walk_slot, w.status, w.reject_reason
		FROM walks w
		JOIN users u ON u.id = w.user_id
		JOIN pets p ON p.id = w.pet_id
		ORDER BY w.id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var list []domain.Walk
	for rows.Next() {
		var item domain.Walk
		if err := rows.Scan(&item.ID, &item.UserID, &item.Username, &item.PetID, &item.PetName, &item.WalkSlot, &item.Status, &item.RejectReason); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *Repo) UpdateWalkStatus(ctx context.Context, walkID int, status, rejectReason string) error {
	_, err := r.Db.ExecContext(ctx,
		"UPDATE walks SET status = $1, reject_reason = $2 WHERE id = $3",
		status, rejectReason, walkID,
	)
	return err
}

var ErrSlotAlreadyBooked = errors.New("это время прогулки уже занято")

func (r *Repo) GetAvailableWalkSlots(ctx context.Context) ([]domain.WalkSlot, error) {
	rows, err := r.Db.QueryContext(ctx, `
		SELECT id, slot_label, is_booked
		FROM walk_slots
		WHERE is_booked = FALSE
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var slots []domain.WalkSlot
	for rows.Next() {
		var s domain.WalkSlot
		if err := rows.Scan(&s.ID, &s.SlotLabel, &s.IsBooked); err != nil {
			return nil, err
		}
		slots = append(slots, s)
	}
	return slots, rows.Err()
}
