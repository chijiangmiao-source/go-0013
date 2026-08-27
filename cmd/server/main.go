package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"nearshore-multibeam-correction-archive/internal/api"
)

func main() {
	dbPath := os.Getenv("ARCHIVE_DB")
	if dbPath == "" {
		dbPath = "archive.db"
	}
	app, err := api.NewPersistentApp(context.Background(), dbPath, time.Now)
	if err != nil {
		log.Fatalf("open archive database: %v", err)
	}
	defer app.Close()
	staticDir := os.DirFS("frontend/dist")
	addr := ":8080"
	if fromEnv := os.Getenv("ADDR"); fromEnv != "" {
		addr = fromEnv
	}
	log.Printf("serving nearshore multibeam correction archive on %s", addr)
	log.Fatal(http.ListenAndServe(addr, api.NewServer(app, api.Options{StaticFS: staticDir})))
}
