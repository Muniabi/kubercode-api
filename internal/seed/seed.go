package seed

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func Run(ctx context.Context, store *db.Store) error {
	if err := ensureAdmin(ctx, store); err != nil {
		return err
	}
	return ensureDemoContent(ctx, store)
}

func ensureAdmin(ctx context.Context, store *db.Store) error {
	email := "admin@kubercode.local"
	var existing models.User
	err := store.Users.FindOne(ctx, bson.M{"email": email}).Decode(&existing)
	if err == nil {
		if existing.Role != models.RoleAdmin {
			_, _ = store.Users.UpdateOne(ctx, bson.M{"_id": existing.ID}, bson.M{
				"$set": bson.M{"role": models.RoleAdmin, "updatedAt": time.Now().UTC()},
			})
		}
		log.Printf("seed: admin user exists (%s)", email)
		return nil
	}
	if err != mongo.ErrNoDocuments {
		return err
	}

	password := os.Getenv("SEED_ADMIN_PASSWORD")
	if password == "" {
		password = "admin123456"
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = store.Users.InsertOne(ctx, models.User{
		Email:        email,
		PasswordHash: hash,
		DisplayName:  "Admin",
		Role:         models.RoleAdmin,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return err
	}
	log.Printf("seed: created admin %s (password from SEED_ADMIN_PASSWORD or default)", email)
	return nil
}

func ensureDemoContent(ctx context.Context, store *db.Store) error {
	var existing models.Track
	err := store.Tracks.FindOne(ctx, bson.M{"slug": "javascript"}).Decode(&existing)
	if err == nil {
		log.Printf("seed: demo track javascript already present")
		return nil
	}
	if err != mongo.ErrNoDocuments {
		return err
	}

	now := time.Now().UTC()
	track := models.Track{
		Slug:        "javascript",
		Title:       "JavaScript",
		Description: "Основы языка, замыкания, async/await, работа с DOM и современный ES2024+",
		Icon:        "https://cdn.jsdelivr.net/gh/glincker/thesvg@main/public/icons/javascript/default.svg",
		Color:       "from-yellow-500/20 to-yellow-600/5",
		Border:      "hover:border-yellow-400/40 dark:hover:border-yellow-400/30",
		Difficulty:  models.DifficultyBeginner,
		Tags:        []string{"ES2024", "async", "DOM"},
		HoursLabel:  "12 ч",
		SortOrder:   1,
		Published:   true,
		Tagline:     "Язык веба — от кнопок до полноценных приложений",
		Overview:    "JavaScript делает страницы живыми: обрабатывает клики, ходит на сервер, рисует интерфейсы.",
		UsedFor:     "Интерактивные сайты, SPA, расширения браузера, серверы на Node.js.",
		CompanyStory: "На JavaScript построены продукты вроде Netflix UI и часть инфраструктуры Slack.",
		Motivation:  "После первых модулей ты уже сможешь собрать мини-приложение.",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	res, err := store.Tracks.InsertOne(ctx, track)
	if err != nil {
		return err
	}
	trackID := res.InsertedID.(primitive.ObjectID)

	mod := models.Module{
		TrackID:     trackID,
		Key:         "basics",
		Title:       "Введение в JavaScript",
		Description: "Основы синтаксиса, переменные и типы данных",
		SortOrder:   1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	modRes, err := store.Modules.InsertOne(ctx, mod)
	if err != nil {
		return err
	}
	moduleID := modRes.InsertedID.(primitive.ObjectID)

	exercises := []models.Exercise{
		{
			ModuleID: moduleID, TrackID: trackID,
			Title: "Hello, World!", Type: models.ExerciseTutorial, SortOrder: 1,
			CreatedAt: now, UpdatedAt: now,
		},
		{
			ModuleID: moduleID, TrackID: trackID,
			Title: "Умная сумма чисел", Type: models.ExercisePractice, SortOrder: 2,
			CreatedAt: now, UpdatedAt: now,
		},
	}
	docs := make([]interface{}, len(exercises))
	for i := range exercises {
		docs[i] = exercises[i]
	}
	if _, err := store.Exercises.InsertMany(ctx, docs); err != nil {
		return err
	}

	_, err = store.Resources.InsertOne(ctx, models.Resource{
		TrackID:   trackID,
		Title:     "Современный учебник JavaScript",
		URL:       "https://learn.javascript.ru/",
		Note:      "Главный русскоязычный справочник",
		SortOrder: 1,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return err
	}

	_, _ = store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
		"$set": bson.M{"modulesCount": 1, "exerciseCount": 2, "updatedAt": time.Now().UTC()},
	})
	log.Printf("seed: created demo javascript track + module + 2 exercises + resource")
	return nil
}
