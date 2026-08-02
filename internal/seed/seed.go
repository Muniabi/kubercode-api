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
		backfillDemoExercises(ctx, store, existing.ID)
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
		tutorialHelloWorld(moduleID, trackID, now),
		{
			ModuleID: moduleID, TrackID: trackID,
			Title: "Умная сумма чисел", Type: models.ExercisePractice, SortOrder: 2,
			CreatedAt: now, UpdatedAt: now,
		},
		practiceCounter(moduleID, trackID, now),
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
		"$set": bson.M{"modulesCount": 1, "exerciseCount": 3, "updatedAt": time.Now().UTC()},
	})
	log.Printf("seed: created demo javascript track + module + 3 exercises + resource")
	return nil
}

func tutorialHelloWorld(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Hello, World!", Type: models.ExerciseTutorial, SortOrder: 1,
		Description: "Короткое введение в JavaScript: что это за язык и зачем он нужен в вебе.",
		Article: `## Добро пожаловать в JavaScript

JavaScript — язык, который делает веб-страницы живыми: реагирует на клики, загружает данные и обновляет интерфейс без перезагрузки.

В этом треке ты пойдёшь от простых идей к практике: сначала теория модуля, потом задачи с кодом.

### Что важно запомнить

1. Код выполняется в браузере (и на сервере — в Node.js).
2. Функции и переменные — основные кирпичики.
3. Ошибки — нормальная часть обучения: читай подсказки и пробуй снова.

Когда будешь готов — нажми **Продолжить** и переходи к первой практике.`,
		VideoURL: "https://www.youtube.com/embed/PkZNo7MFNFg",
		Materials: []models.ExerciseMaterial{
			{Title: "learn.javascript.ru — введение", URL: "https://learn.javascript.ru/intro", Note: "Русскоязычный учебник"},
			{Title: "MDN: JavaScript", URL: "https://developer.mozilla.org/ru/docs/Web/JavaScript", Note: "Справочник"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func practiceCounter(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Счётчик вызовов", Type: models.ExercisePractice, SortOrder: 3,
		Description: "Напиши функцию `createCounter`, которая возвращает функцию-счётчик. Каждый вызов счётчика должен увеличивать внутреннее значение на 1 и возвращать его.",
		Example:     "const counter = createCounter();\ncounter(); // 1\ncounter(); // 2\ncounter(); // 3",
		Language:    "javascript",
		StarterCode: "function createCounter() {\n  let count = 0;\n  return function() {\n    count++;\n    return count;\n  };\n}",
		SolutionFileName: "solution.js",
		Tests: []models.TestCase{
			{ID: "t1", Label: "Первый вызов возвращает 1", Code: "const c = createCounter(); if (c() !== 1) throw new Error('Ожидалось 1');"},
			{ID: "t2", Label: "Второй вызов возвращает 2", Code: "const c = createCounter(); c(); if (c() !== 2) throw new Error('Ожидалось 2');"},
			{ID: "t3", Label: "Раздельное состояние у разных счётчиков", Code: "const c1 = createCounter(); const c2 = createCounter(); c1(); if (c1() !== 2 || c2() !== 1) throw new Error('Изоляция не работает');"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func backfillDemoExercises(ctx context.Context, store *db.Store, trackID primitive.ObjectID) {
	var firstMod models.Module
	if err := store.Modules.FindOne(ctx, bson.M{"trackId": trackID}).Decode(&firstMod); err != nil {
		return
	}
	now := time.Now().UTC()

	var hello models.Exercise
	errHello := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Hello, World!"}).Decode(&hello)
	if errHello == nil && hello.Article == "" {
		t := tutorialHelloWorld(firstMod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": hello.ID}, bson.M{
			"$set": bson.M{
				"type":        models.ExerciseTutorial,
				"description": t.Description,
				"article":     t.Article,
				"videoUrl":    t.VideoURL,
				"materials":   t.Materials,
				"updatedAt":   now,
			},
		})
		log.Printf("seed: backfilled theory content for Hello, World!")
	}

	var counterEx models.Exercise
	errEx := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Счётчик вызовов"}).Decode(&counterEx)
	if errEx == mongo.ErrNoDocuments {
		ex := practiceCounter(firstMod.ID, trackID, now)
		_, _ = store.Exercises.InsertOne(ctx, ex)
		log.Printf("seed: added 'Счётчик вызовов' exercise to existing javascript track")
	}
}
