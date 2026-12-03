package domain

type User struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
}

type Pet struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Species     string `json:"species"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type Request struct {
	ID     int    `json:"id"`
	UserID int    `json:"user_id"`
	PetID  int    `json:"pet_id"`
	Status string `json:"status"`
}
type AdoptionRequest struct {
	ID           int
	UserID       int
	Username     string
	PetID        int
	PetName      string
	Status       string
	RejectReason string
}
type Walk struct {
	ID           int
	UserID       int
	Username     string
	PetID        int
	PetName      string
	WalkSlot     string
	Status       string
	RejectReason string
}
type WalkSlot struct {
	ID        int
	SlotLabel string
	IsBooked  bool
}
