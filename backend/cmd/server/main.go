package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"example.com/pagliaro/cmd/server/internal/app"
	"example.com/pagliaro/cmd/server/internal/httpapi"
)

func main() {
	dbPath := getenv("PAGLIARO_DB", "data/app.db")
	store, err := openConfiguredStore(dbPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()
	if err := store.BootstrapDevUser(
		context.Background(),
		os.Getenv("BOOTSTRAP_DEV_NAME"),
		os.Getenv("BOOTSTRAP_DEV_EMAIL"),
		os.Getenv("BOOTSTRAP_DEV_PASSWORD"),
	); err != nil {
		log.Fatalf("bootstrap dev user: %v", err)
	}

	addr := listenAddr()
	log.Printf("Listening http://%s", addr)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(httpServer.ListenAndServe())
}

func openConfiguredStore(dbPath string) (*app.Store, error) {
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		return app.OpenPostgresStore(databaseURL)
	}
	return app.OpenStore(dbPath)
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func listenAddr() string {
	if value := os.Getenv("ADDR"); value != "" {
		return value
	}
	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}
	return "127.0.0.1:8000"
}
