package main

import (
	"log"
	"net/http"
	"os"

	"shelter/internal/handles"
	"shelter/internal/middle"
	"shelter/internal/repo"
)

func main() {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "postgres://postgres:postgres@localhost:5432/shelter?sslmode=disable"
	}

	database := repo.New(connStr)
	defer func() { _ = database.Db.Close() }()

	sessions := middle.NewSessionStore()
	h := handles.New(database, sessions)

	mux := http.NewServeMux()
	mux.HandleFunc("/register", h.Register)
	mux.HandleFunc("/login", h.Login)
	mux.HandleFunc("/logout", h.Logout)
	mux.HandleFunc("/pets", sessions.RequireAuth(h.ListPets))
	mux.HandleFunc("/pets/add", sessions.RequireAdmin(h.AddPet))
	mux.HandleFunc("/pets/update", sessions.RequireAdmin(h.UpdatePet))
	mux.HandleFunc("/pets/delete", sessions.RequireAdmin(h.DeletePet))
	mux.HandleFunc("/adopt", sessions.RequireAuth(h.AdoptPet))
	mux.HandleFunc("/requests", sessions.RequireAuth(h.ListRequests))
	mux.HandleFunc("/requests/status", sessions.RequireAdmin(h.UpdateRequestStatus))
	mux.HandleFunc("/walks", sessions.RequireAuth(h.ListWalks))
	mux.HandleFunc("/walks/book", sessions.RequireAuth(h.BookWalk))
	mux.HandleFunc("/walks/status", sessions.RequireAdmin(h.UpdateWalkStatus))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/pets", http.StatusSeeOther)
	})

	addr := ":8080"
	log.Printf("сервер запущен на http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("ошибка запуска сервера: %v", err)
	}
}
