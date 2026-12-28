// Command inventory-svc serves the inventory API.
//
//	INVENTORY_ADDR  listen address (default :8081)
//	INVENTORY_FILE  seed data      (default data/inventory.json)
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"stallmart/internal/inventory"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	addr := env("INVENTORY_ADDR", ":8081")
	seed, err := inventory.LoadSeed(env("INVENTORY_FILE", "data/inventory.json"))
	if err != nil {
		log.Fatalf("load seed: %v", err)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           inventory.Handler(inventory.NewStore(seed)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("inventory-svc listening on %s (%d items)", addr, len(seed))
	log.Fatal(srv.ListenAndServe())
}
