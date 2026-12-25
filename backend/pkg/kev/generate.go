//go:build ignore

// Brings catalog.json up to date, with the checks the server makes. Run it with go generate.
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"defendit/pkg/config"
	"defendit/pkg/kev"
)

func main() {
	replaced, err := kev.Refresh(context.Background(), http.DefaultClient, config.DefaultKEVCatalogURL)
	if err != nil {
		log.Fatal(err)
	}
	if !replaced {
		log.Print("catalog.json is already the newest catalog")
		return
	}
	data, err := kev.Snapshot()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("catalog.json", data, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Print("catalog.json was updated")
}
