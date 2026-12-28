// Command order-svc serves the stallmart order API (v2, and the deprecated v1).
//
//	ORDER_ADDR     listen address        (default :8080)
//	INVENTORY_URL  inventory-svc base URL (default http://127.0.0.1:8081)
//	CATALOG_FILE   price list            (default data/catalog.json)
//	STORE          memory (default) | file
//	DATA_DIR       directory for STORE=file (required then)
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"stallmart/internal/order"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	addr := env("ORDER_ADDR", ":8080")
	invURL := env("INVENTORY_URL", "http://127.0.0.1:8081")
	catalog, err := order.LoadCatalog(env("CATALOG_FILE", "data/catalog.json"))
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	var repo order.Repository
	switch st := os.Getenv("STORE"); st {
	case "", "memory":
		repo = order.NewMemoryStore()
	case "file":
		dir := os.Getenv("DATA_DIR")
		if dir == "" {
			log.Fatal("STORE=file needs DATA_DIR")
		}
		fs, err := order.OpenFileStore(dir)
		if err != nil {
			log.Fatalf("open file store: %v", err)
		}
		repo = fs
	default:
		log.Fatalf("unknown STORE %q (want memory or file)", st)
	}
	svc := order.NewService(repo, order.NewInventoryClient(invURL), catalog)
	srv := &http.Server{
		Addr:              addr,
		Handler:           order.Handler(svc),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("order-svc listening on %s, inventory at %s", addr, invURL)
	log.Fatal(srv.ListenAndServe())
}
