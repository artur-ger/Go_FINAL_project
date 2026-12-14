package main

import (
	"log"

	"spendwise/internal/config"
	"spendwise/internal/migrate"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := migrate.Up(cfg.DatabaseURL); err != nil {
		log.Fatal(err)
	}
	log.Println("migrations applied")
}
