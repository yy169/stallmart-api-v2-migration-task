// Command order-svc serves the stallmart order API (v1).
//
//	ORDER_ADDR     listen address        (default :8080)
//	INVENTORY_URL  inventory-svc base URL (default http://127.0.0.1:8081)
//	CATALOG_FILE   price list            (default data/catalog.json)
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
	svc := order.NewService(order.NewStore(), order.NewInventoryClient(invURL), catalog)
	srv := &http.Server{
		Addr:              addr,
		Handler:           order.Handler(svc),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("order-svc listening on %s, inventory at %s", addr, invURL)
	log.Fatal(srv.ListenAndServe())
}
