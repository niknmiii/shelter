package repo

import (
	"database/sql"
	"log"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Repo struct {
	Db *sql.DB
}

func New(connStr string) *Repo {
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		log.Fatalf("Ошибка открытия БД: %v", err)
	}

	if err := db.Ping(); err != nil {
		log.Fatalf("БД не отвечает: %v", err)
	}

	return &Repo{Db: db}
}
