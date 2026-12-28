// Command inventory-svc serves the inventory API.
//
//	INVENTORY_ADDR  listen address (default :8081)
//	INVENTORY_FILE  seed data      (default data/inventory.json)
//	STORE           memory (default) | file
//	DATA_DIR        directory for STORE=file (required then); the seed is only
//	                used when the directory holds no state yet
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
	var store *inventory.Store
	switch st := os.Getenv("STORE"); st {
	case "", "memory":
		store = inventory.NewStore(seed)
	case "file":
		dir := os.Getenv("DATA_DIR")
		if dir == "" {
			log.Fatal("STORE=file needs DATA_DIR")
		}
		if store, err = inventory.OpenFileStore(dir, seed); err != nil {
			log.Fatalf("open file store: %v", err)
		}
	default:
		log.Fatalf("unknown STORE %q (want memory or file)", st)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           inventory.Handler(store),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("inventory-svc listening on %s (%d items)", addr, len(store.Items()))
	log.Fatal(srv.ListenAndServe())
}
