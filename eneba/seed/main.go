// Seeds the database with the demo catalog and encrypted demo keys.
package main

import (
	"context"
	"log"

	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/seed"
)

func main() {
	cfg := config.MustLoad()

	cipher, err := crypto.New(cfg.Keys.EncryptionKey)
	if err != nil {
		log.Fatal(err)
	}
	postgres, err := database.NewPool(cfg.Postgres)
	if err != nil {
		log.Fatal(err)
	}
	defer postgres.Pool.Close()

	if err := seed.Run(context.Background(), postgres.Pool, cipher); err != nil {
		log.Fatal(err)
	}
	log.Println("demo catalog is ready")
}
