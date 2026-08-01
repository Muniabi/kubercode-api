package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/Muniabi/kubercode-api/internal/config"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/seed"
	"github.com/Muniabi/kubercode-api/internal/server"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load(".env.local")

	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := db.Connect(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Printf("mongo connection failed: %v", err)
		log.Println("hint: docker compose up -d  (from kubercode-api)")
		os.Exit(1)
	}
	defer func() {
		_ = store.Close(context.Background())
	}()

	if cfg.SeedOnBoot {
		seedCtx, seedCancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err := seed.Run(seedCtx, store); err != nil {
			log.Printf("seed warning: %v", err)
		}
		seedCancel()
	}

	r := server.New(cfg, store)

	addr := ":" + cfg.Port
	log.Printf("kubercode-api listening on http://localhost%s", addr)
	log.Printf("mongo: %s / %s", cfg.MongoURI, cfg.MongoDB)
	log.Printf("CORS origins: %s", strings.Join(cfg.CORSOrigins, ", "))

	if err := r.Run(addr); err != nil {
		log.Println(err)
		os.Exit(1)
	}
}
