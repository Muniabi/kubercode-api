package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/Muniabi/kubercode-api/internal/config"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/seed"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load(".env.local")

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := db.Connect(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Printf("mongo connection failed: %v", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close(context.Background()) }()

	if err := seed.Run(ctx, store); err != nil {
		log.Printf("seed failed: %v", err)
		os.Exit(1)
	}
	log.Println("seed ok")
}
