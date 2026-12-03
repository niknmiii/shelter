package handles

import (
	"errors"
	"html/template"
	"net/http"
	"path/filepath"
	"shelter/internal/domain"
	"shelter/internal/middle"
	"shelter/internal/repo"
	"strconv"
	"strings"
)

type Handler struct {
	repo     *repo.Repo
	sessions *middle.SessionStore
}

func New(r *repo.Repo, s *middle.SessionStore) *Handler {
	return &Handler{repo: r, sessions: s}
}

func renderTemplate(w http.ResponseWriter, tmpl string, data any) {
	path := filepath.Join("web", "templates", tmpl)
	t, err := template.ParseFiles(path)
	if err != nil {
		http.Error(w, "Ошибка загрузки шаблона: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_ = t.Execute(w, data)
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		renderTemplate(w, "register.html", nil)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")
	role := r.FormValue("role")
	if role != "admin" {
		role = "client"
	}

	hashed, err := middle.HashPassword(password)
	if err != nil {
		http.Error(w, "Ошибка хэширования пароля", http.StatusInternalServerError)
		return
	}

	user := domain.User{
		Username:     username,
		PasswordHash: hashed,
		Role:         role,
	}

	if err := h.repo.CreateUser(r.Context(), user); err != nil {
		http.Error(w, "Не удалось создать пользователя", http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		renderTemplate(w, "login.html", nil)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	user, err := h.repo.GetUserByUsername(r.Context(), username)
	if err != nil || !middle.CheckPasswordHash(password, user.PasswordHash) {
		http.Error(w, "Неверный логин или пароль", http.StatusUnauthorized)
		return
	}

	token, err := h.sessions.Create(middle.SessionData{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
	})
	if err != nil {
		http.Error(w, "Ошибка создания сессии", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
	})

	http.Redirect(w, r, "/pets", http.StatusSeeOther)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("session_token"); err == nil {
		h.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   "session_token",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) ListPets(w http.ResponseWriter, r *http.Request) {
	pets, err := h.repo.GetPets(r.Context())
	if err != nil {
		http.Error(w, "Ошибка загрузки списка питомцев", http.StatusInternalServerError)
		return
	}

	walkSlots, err := h.repo.GetAvailableWalkSlots(r.Context())
	if err != nil {
		http.Error(w, "Ошибка загрузки слотов прогулок", http.StatusInternalServerError)
		return
	}

	user, _ := r.Context().Value(middle.UserContextKey).(middle.SessionData)

	var notice string
	switch r.URL.Query().Get("msg") {
	case "requested":
		notice = "Заявка на опеку успешно отправлена."
	case "duplicate":
		notice = "Вы уже подавали заявку на этого питомца."
	case "unavailable":
		notice = "Этот питомец уже обрёл дом или недоступен для заявки."
	case "error":
		notice = "Не удалось отправить заявку. Попробуйте ещё раз."
	case "updated":
		notice = "Данные питомца обновлены."
	case "deleted":
		notice = "Питомец удалён из каталога."
	case "walk_booked":
		notice = "Запись на прогулку отправлена на подтверждение."
	case "walk_unavailable":
		notice = "Этот питомец сейчас недоступен для прогулки."
	case "slot_booked":
		notice = "Это время прогулки уже занято. Выберите другой слот."

	}

	data := struct {
		Pets      []domain.Pet
		WalkSlots []domain.WalkSlot
		User      middle.SessionData
		Notice    string
	}{
		Pets:      pets,
		WalkSlots: walkSlots,
		User:      user,
		Notice:    notice,
	}

	renderTemplate(w, "pets.html", data)
}
func (h *Handler) AddPet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	pet := domain.Pet{
		Name:        r.FormValue("name"),
		Species:     r.FormValue("species"),
		Description: r.FormValue("description"),
	}

	if err := h.repo.CreatePet(r.Context(), pet); err != nil {
		http.Error(w, "Не удалось добавить питомца", http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, "/pets", http.StatusSeeOther)
}

func (h *Handler) AdoptPet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	petID, err := strconv.Atoi(r.FormValue("pet_id"))
	if err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	err = h.repo.CreateRequest(r.Context(), user.UserID, petID)
	if err != nil {
		if errors.Is(err, repo.ErrPetNotAvailable) {
			http.Redirect(w, r, "/pets?msg=unavailable", http.StatusSeeOther)
			return
		}
		if errors.Is(err, repo.ErrDuplicateRequest) {
			http.Redirect(w, r, "/pets?msg=duplicate", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/pets?msg=requested", http.StatusSeeOther)
}

func (h *Handler) ListRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var (
		reqs []domain.AdoptionRequest
		err  error
	)
	if user.Role == "admin" {
		reqs, err = h.repo.GetAllRequests(r.Context())
	} else {
		reqs, err = h.repo.GetRequestsByUser(r.Context(), user.UserID)
	}
	if err != nil {
		http.Error(w, "Ошибка загрузки заявок", http.StatusInternalServerError)
		return
	}

	data := struct {
		Requests []domain.AdoptionRequest
		User     middle.SessionData
	}{
		Requests: reqs,
		User:     user,
	}

	renderTemplate(w, "requests.html", data)
}

func (h *Handler) UpdateRequestStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok || user.Role != "admin" {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}

	reqID, err := strconv.Atoi(r.FormValue("request_id"))
	if err != nil {
		http.Error(w, "Некорректный ID заявки", http.StatusBadRequest)
		return
	}

	var (
		newStatus    string
		rejectReason string
	)
	switch r.FormValue("action") {
	case "approve":
		newStatus = "approved"
		rejectReason = ""
	case "reject":
		newStatus = "rejected"
		rejectReason = strings.TrimSpace(r.FormValue("reject_reason"))
		if rejectReason == "" {
			rejectReason = "Причина не указана"
		}
	default:
		http.Error(w, "Некорректное действие", http.StatusBadRequest)
		return
	}

	if err := h.repo.UpdateRequestStatus(r.Context(), reqID, newStatus, rejectReason); err != nil {
		http.Error(w, "Не удалось обновить статус заявки", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/requests", http.StatusSeeOther)
}
func (h *Handler) UpdatePet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok || user.Role != "admin" {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}

	petID, err := strconv.Atoi(r.FormValue("pet_id"))
	if err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	pet := domain.Pet{
		ID:          petID,
		Name:        strings.TrimSpace(r.FormValue("name")),
		Species:     strings.TrimSpace(r.FormValue("species")),
		Description: strings.TrimSpace(r.FormValue("description")),
	}

	if pet.Name == "" || pet.Species == "" {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	if err := h.repo.UpdatePet(r.Context(), pet); err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/pets?msg=updated", http.StatusSeeOther)
}

func (h *Handler) DeletePet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok || user.Role != "admin" {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}

	petID, err := strconv.Atoi(r.FormValue("pet_id"))
	if err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	if err := h.repo.DeletePet(r.Context(), petID); err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/pets?msg=deleted", http.StatusSeeOther)
}
func (h *Handler) BookWalk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	petID, err := strconv.Atoi(r.FormValue("pet_id"))
	if err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	slotID, err := strconv.Atoi(r.FormValue("slot_id"))
	if err != nil {
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	if err := h.repo.CreateWalk(r.Context(), user.UserID, petID, slotID); err != nil {
		if errors.Is(err, repo.ErrPetNotAvailableForWalk) {
			http.Redirect(w, r, "/pets?msg=walk_unavailable", http.StatusSeeOther)
			return
		}
		if errors.Is(err, repo.ErrSlotAlreadyBooked) {
			http.Redirect(w, r, "/pets?msg=slot_booked", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/pets?msg=error", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/pets?msg=walk_booked", http.StatusSeeOther)
}

func (h *Handler) ListWalks(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var (
		walks []domain.Walk
		err   error
	)
	if user.Role == "admin" {
		walks, err = h.repo.GetAllWalks(r.Context())
	} else {
		walks, err = h.repo.GetWalksByUser(r.Context(), user.UserID)
	}
	if err != nil {
		http.Error(w, "Ошибка загрузки списка прогулок", http.StatusInternalServerError)
		return
	}

	data := struct {
		Walks []domain.Walk
		User  middle.SessionData
	}{
		Walks: walks,
		User:  user,
	}

	renderTemplate(w, "walks.html", data)
}

func (h *Handler) UpdateWalkStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	user, ok := r.Context().Value(middle.UserContextKey).(middle.SessionData)
	if !ok || user.Role != "admin" {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}

	walkID, err := strconv.Atoi(r.FormValue("walk_id"))
	if err != nil {
		http.Error(w, "Некорректный ID прогулки", http.StatusBadRequest)
		return
	}

	var (
		newStatus    string
		rejectReason string
	)
	switch r.FormValue("action") {
	case "approve":
		newStatus = "approved"
	case "reject":
		newStatus = "rejected"
		rejectReason = strings.TrimSpace(r.FormValue("reject_reason"))
		if rejectReason == "" {
			rejectReason = "Причина не указана"
		}
	default:
		http.Error(w, "Некорректное действие", http.StatusBadRequest)
		return
	}

	if err := h.repo.UpdateWalkStatus(r.Context(), walkID, newStatus, rejectReason); err != nil {
		http.Error(w, "Не удалось обновить статус прогулки", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/walks", http.StatusSeeOther)
}
