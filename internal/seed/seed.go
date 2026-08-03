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
	if err := ensureJSTrack(ctx, store); err != nil {
		return err
	}
	return ensureGoTrack(ctx, store)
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
	log.Printf("seed: created admin %s", email)
	return nil
}

func ensureJSTrack(ctx context.Context, store *db.Store) error {
	var existing models.Track
	err := store.Tracks.FindOne(ctx, bson.M{"slug": "javascript"}).Decode(&existing)
	if err == nil {
		backfillJS(ctx, store, existing.ID)
		log.Printf("seed: demo track javascript already present")
		return nil
	}
	if err != mongo.ErrNoDocuments {
		return err
	}

	now := time.Now().UTC()
	track := models.Track{
		Slug: "javascript", Title: "JavaScript",
		Description: "Основы языка, замыкания, async/await, работа с DOM и современный ES2024+",
		Icon:        "https://cdn.jsdelivr.net/gh/glincker/thesvg@main/public/icons/javascript/default.svg",
		Color:       "from-yellow-500/20 to-yellow-600/5",
		Border:      "hover:border-yellow-400/40 dark:hover:border-yellow-400/30",
		Difficulty:  models.DifficultyBeginner,
		Tags:        []string{"ES2024", "async", "DOM"},
		HoursLabel:  "12 ч", SortOrder: 1, Published: true,
		Tagline: "Язык веба — от кнопок до полноценных приложений",
		Overview: "JavaScript делает страницы живыми: обрабатывает клики, ходит на сервер, рисует интерфейсы.",
		UsedFor: "Интерактивные сайты, SPA, расширения браузера, серверы на Node.js.",
		CompanyStory: "На JavaScript построены продукты вроде Netflix UI и часть инфраструктуры Slack.",
		Motivation: "После первых модулей ты уже сможешь собрать мини-приложение.",
		CreatedAt: now, UpdatedAt: now,
	}
	res, err := store.Tracks.InsertOne(ctx, track)
	if err != nil {
		return err
	}
	trackID := res.InsertedID.(primitive.ObjectID)

	modRes, err := store.Modules.InsertOne(ctx, models.Module{
		TrackID: trackID, Key: "basics", Title: "Введение в JavaScript",
		Description: "Основы синтаксиса, переменные и типы данных",
		SortOrder: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return err
	}
	moduleID := modRes.InsertedID.(primitive.ObjectID)

	exercises := []models.Exercise{
		tutorialHelloWorld(moduleID, trackID, now),
		practiceSmartSum(moduleID, trackID, now),
		practiceCounter(moduleID, trackID, now),
	}
	docs := make([]interface{}, len(exercises))
	for i := range exercises {
		docs[i] = exercises[i]
	}
	if _, err := store.Exercises.InsertMany(ctx, docs); err != nil {
		return err
	}

	_, _ = store.Resources.InsertOne(ctx, models.Resource{
		TrackID: trackID, Title: "Современный учебник JavaScript",
		URL: "https://learn.javascript.ru/", Note: "Главный русскоязычный справочник",
		SortOrder: 1, CreatedAt: now, UpdatedAt: now,
	})
	_, _ = store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
		"$set": bson.M{"modulesCount": 1, "exerciseCount": 3, "updatedAt": now},
	})
	log.Printf("seed: created javascript track")
	return nil
}

func ensureGoTrack(ctx context.Context, store *db.Store) error {
	var existing models.Track
	err := store.Tracks.FindOne(ctx, bson.M{"slug": "go"}).Decode(&existing)
	if err == nil {
		backfillGo(ctx, store, existing.ID)
		log.Printf("seed: demo track go already present")
		return nil
	}
	if err != mongo.ErrNoDocuments {
		return err
	}

	now := time.Now().UTC()
	track := models.Track{
		Slug: "go", Title: "Go",
		Description: "Быстрый язык для бэкенда, CLI и облачных сервисов",
		Icon:        "https://cdn.jsdelivr.net/gh/glincker/thesvg@main/public/icons/go/default.svg",
		Color:       "from-cyan-500/20 to-cyan-600/5",
		Border:      "hover:border-cyan-400/40 dark:hover:border-cyan-400/30",
		Difficulty:  models.DifficultyBeginner,
		Tags:        []string{"backend", "concurrency", "CLI"},
		HoursLabel:  "10 ч", SortOrder: 2, Published: true,
		Tagline: "Простой синтаксис, быстрый runtime, отличный tooling",
		Overview: "Go используют для API, микросервисов, DevOps-утилит и Kubernetes-экосистемы.",
		UsedFor: "Серверы, CLI, облачные агенты, инфраструктура.",
		CompanyStory: "На Go написаны Docker, Kubernetes, Terraform и часть инфраструктуры Google.",
		Motivation: "После пары модулей ты напишешь свой маленький HTTP-сервис.",
		CreatedAt: now, UpdatedAt: now,
	}
	res, err := store.Tracks.InsertOne(ctx, track)
	if err != nil {
		return err
	}
	trackID := res.InsertedID.(primitive.ObjectID)

	modRes, err := store.Modules.InsertOne(ctx, models.Module{
		TrackID: trackID, Key: "basics", Title: "Введение в Go",
		Description: "Пакеты, функции, типы и первый код",
		SortOrder: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return err
	}
	moduleID := modRes.InsertedID.(primitive.ObjectID)

	exercises := []models.Exercise{
		tutorialGoIntro(moduleID, trackID, now),
		practiceGoHello(moduleID, trackID, now),
		practiceGoAdd(moduleID, trackID, now),
	}
	docs := make([]interface{}, len(exercises))
	for i := range exercises {
		docs[i] = exercises[i]
	}
	if _, err := store.Exercises.InsertMany(ctx, docs); err != nil {
		return err
	}
	_, _ = store.Resources.InsertOne(ctx, models.Resource{
		TrackID: trackID, Title: "A Tour of Go",
		URL: "https://go.dev/tour/", Note: "Официальный интерактивный тур",
		SortOrder: 1, CreatedAt: now, UpdatedAt: now,
	})
	_, _ = store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
		"$set": bson.M{"modulesCount": 1, "exerciseCount": 3, "updatedAt": now},
	})
	log.Printf("seed: created go track")
	return nil
}

func tutorialHelloWorld(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Hello, World!", Type: models.ExerciseTutorial, SortOrder: 1, Points: 5,
		Language:    "javascript",
		Description: "Короткое введение в JavaScript: что это за язык и зачем он нужен в вебе.",
		Article: `## Добро пожаловать в JavaScript

JavaScript — язык, который делает веб-страницы живыми: реагирует на клики, загружает данные и обновляет интерфейс без перезагрузки.

В этом треке ты пойдёшь от простых идей к практике: сначала теория модуля, потом задачи с кодом.

### Что важно запомнить

1. Код выполняется в браузере (и на сервере — в Node.js).
2. Функции и переменные — основные кирпичики.
3. Ошибки — нормальная часть обучения: читай подсказки и пробуй снова.

Когда будешь готов — нажми **Продолжить** и переходи к первой практике.`,
		Materials: []models.ExerciseMaterial{
			{Title: "learn.javascript.ru — введение", URL: "https://learn.javascript.ru/intro", Note: "Русскоязычный учебник"},
			{Title: "MDN: JavaScript", URL: "https://developer.mozilla.org/ru/docs/Web/JavaScript", Note: "Справочник"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func practiceSmartSum(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Умная сумма чисел", Type: models.ExercisePractice, SortOrder: 2, Points: 10,
		Description: "Напиши функцию `smartSum(a, b)`, которая возвращает сумму двух чисел. Если один из аргументов не число — верни `0`.",
		Example:     "smartSum(2, 3); // 5\nsmartSum(2, 'x'); // 0",
		Language:    "javascript",
		StarterCode: "function smartSum(a, b) {\n  // твой код\n}\n",
		SolutionFileName: "solution.js",
		Tests: []models.TestCase{
			{ID: "t1", Label: "Сумма 2 и 3 равна 5", Code: "if (smartSum(2, 3) !== 5) throw new Error('Ожидалось 5, получили ' + smartSum(2, 3));"},
			{ID: "t2", Label: "Сумма -1 и 4 равна 3", Code: "if (smartSum(-1, 4) !== 3) throw new Error('Ожидалось 3');"},
			{ID: "t3", Label: "Нечисловой аргумент даёт 0", Code: "if (smartSum(2, 'x') !== 0) throw new Error('Ожидалось 0');"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func practiceCounter(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Счётчик вызовов", Type: models.ExercisePractice, SortOrder: 3, Points: 10,
		Description: "Напиши функцию `createCounter`, которая возвращает функцию-счётчик. Каждый вызов счётчика должен увеличивать внутреннее значение на 1 и возвращать его.",
		Example:     "const counter = createCounter();\ncounter(); // 1\ncounter(); // 2",
		Language:    "javascript",
		StarterCode: "function createCounter() {\n  // твой код\n}\n",
		SolutionFileName: "solution.js",
		Tests: []models.TestCase{
			{ID: "t1", Label: "Первый вызов возвращает 1", Code: "const c = createCounter(); if (typeof c !== 'function') throw new Error('createCounter должен вернуть функцию, получили ' + typeof c); const v = c(); if (v !== 1) throw new Error('Ожидалось 1, получили ' + String(v));"},
			{ID: "t2", Label: "Второй вызов возвращает 2", Code: "const c = createCounter(); if (typeof c !== 'function') throw new Error('createCounter должен вернуть функцию'); c(); const v = c(); if (v !== 2) throw new Error('Ожидалось 2, получили ' + String(v));"},
			{ID: "t3", Label: "Раздельное состояние у разных счётчиков", Code: "const c1 = createCounter(); const c2 = createCounter(); if (typeof c1 !== 'function' || typeof c2 !== 'function') throw new Error('createCounter должен вернуть функцию'); c1(); const a = c1(); const b = c2(); if (a !== 2 || b !== 1) throw new Error('Ожидалось c1=2 и c2=1, получили c1=' + a + ', c2=' + b);"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func tutorialGoIntro(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Знакомство с Go", Type: models.ExerciseTutorial, SortOrder: 1, Points: 5,
		Language:    "go",
		Description: "Зачем нужен Go и как устроены пакеты, функции и типы.",
		Article: "## Добро пожаловать в Go\n\n" +
			"Go (Golang) — язык от Google для быстрых и надёжных программ: серверов, CLI и облачных утилит.\n\n" +
			"### Базовые идеи\n\n" +
			"1. Код живёт в **пакетах** (`package main` — точка входа).\n" +
			"2. Функции объявляются через `func`.\n" +
			"3. Типы простые и явные: `int`, `string`, `bool`.\n\n" +
			"Дальше — две короткие практики: приветствие и сложение чисел.",
		Materials: []models.ExerciseMaterial{
			{Title: "A Tour of Go", URL: "https://go.dev/tour/", Note: "Официальный тур"},
			{Title: "Go by Example", URL: "https://gobyexample.com/", Note: "Примеры"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func practiceGoHello(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Приветствие", Type: models.ExercisePractice, SortOrder: 2, Points: 10,
		Description: "Напиши функцию `Greet(name string) string`, которая возвращает строку вида `Hello, <name>!`.",
		Example:     "Greet(\"Ada\") // \"Hello, Ada!\"",
		Language:    "go",
		StarterCode: "package main\n\nfunc Greet(name string) string {\n\t// твой код\n\treturn \"\"\n}\n",
		SolutionFileName: "solution.go",
		Tests: []models.TestCase{
			{ID: "t1", Label: "Greet(Ada) → Hello, Ada!", Code: "if got := Greet(\"Ada\"); got != \"Hello, Ada!\" { panic(fmt.Sprintf(\"ожидалось Hello, Ada!, получили %q\", got)) }"},
			{ID: "t2", Label: "Greet(Go) → Hello, Go!", Code: "if got := Greet(\"Go\"); got != \"Hello, Go!\" { panic(fmt.Sprintf(\"ожидалось Hello, Go!, получили %q\", got)) }"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func practiceGoAdd(moduleID, trackID primitive.ObjectID, now time.Time) models.Exercise {
	return models.Exercise{
		ModuleID: moduleID, TrackID: trackID,
		Title: "Сложение", Type: models.ExercisePractice, SortOrder: 3, Points: 10,
		Description: "Напиши функцию `Add(a, b int) int`, которая возвращает сумму.",
		Example:     "Add(2, 3) // 5",
		Language:    "go",
		StarterCode: "package main\n\nfunc Add(a, b int) int {\n\t// твой код\n\treturn 0\n}\n",
		SolutionFileName: "solution.go",
		Tests: []models.TestCase{
			{ID: "t1", Label: "Add(2, 3) = 5", Code: "if got := Add(2, 3); got != 5 { panic(fmt.Sprintf(\"ожидалось 5, получили %v\", got)) }"},
			{ID: "t2", Label: "Add(-1, 1) = 0", Code: "if got := Add(-1, 1); got != 0 { panic(fmt.Sprintf(\"ожидалось 0, получили %v\", got)) }"},
		},
		CreatedAt: now, UpdatedAt: now,
	}
}

func backfillJS(ctx context.Context, store *db.Store, trackID primitive.ObjectID) {
	var firstMod models.Module
	if err := store.Modules.FindOne(ctx, bson.M{"trackId": trackID}).Decode(&firstMod); err != nil {
		return
	}
	now := time.Now().UTC()

	var hello models.Exercise
	if err := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Hello, World!"}).Decode(&hello); err == nil {
		t := tutorialHelloWorld(firstMod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": hello.ID}, bson.M{"$set": bson.M{
			"type": models.ExerciseTutorial, "description": t.Description, "article": t.Article,
			"videoUrl": "", "materials": t.Materials, "language": "javascript", "points": 5, "updatedAt": now,
		}})
	}

	var sum models.Exercise
	errSum := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Умная сумма чисел"}).Decode(&sum)
	if errSum == mongo.ErrNoDocuments {
		ex := practiceSmartSum(firstMod.ID, trackID, now)
		ex.SortOrder = 2
		_, _ = store.Exercises.InsertOne(ctx, ex)
	} else if errSum == nil && (sum.StarterCode == "" || len(sum.Tests) == 0) {
		ex := practiceSmartSum(firstMod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": sum.ID}, bson.M{"$set": bson.M{
			"type": models.ExercisePractice, "description": ex.Description, "example": ex.Example,
			"language": ex.Language, "starterCode": ex.StarterCode, "solutionFileName": ex.SolutionFileName,
			"tests": ex.Tests, "points": 10, "sortOrder": 2, "updatedAt": now,
		}})
	}

	var counter models.Exercise
	errC := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Счётчик вызовов"}).Decode(&counter)
	if errC == mongo.ErrNoDocuments {
		_, _ = store.Exercises.InsertOne(ctx, practiceCounter(firstMod.ID, trackID, now))
	} else if errC == nil {
		ex := practiceCounter(firstMod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": counter.ID}, bson.M{"$set": bson.M{
			"starterCode": ex.StarterCode, "tests": ex.Tests, "points": 10, "description": ex.Description,
			"example": ex.Example, "language": "javascript", "updatedAt": now,
		}})
	}

	count, _ := store.Exercises.CountDocuments(ctx, mergeActive(trackID))
	_, _ = store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
		"$set": bson.M{"exerciseCount": int(count), "modulesCount": 1, "updatedAt": now},
	})
}

func backfillGo(ctx context.Context, store *db.Store, trackID primitive.ObjectID) {
	var mod models.Module
	if err := store.Modules.FindOne(ctx, bson.M{"trackId": trackID}).Decode(&mod); err != nil {
		return
	}
	now := time.Now().UTC()
	count, _ := store.Exercises.CountDocuments(ctx, mergeActive(trackID))
	if count == 0 {
		docs := []interface{}{
			tutorialGoIntro(mod.ID, trackID, now),
			practiceGoHello(mod.ID, trackID, now),
			practiceGoAdd(mod.ID, trackID, now),
		}
		_, _ = store.Exercises.InsertMany(ctx, docs)
		_, _ = store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
			"$set": bson.M{"exerciseCount": 3, "modulesCount": 1, "updatedAt": now},
		})
		return
	}

	var greet models.Exercise
	if err := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Приветствие"}).Decode(&greet); err == nil {
		ex := practiceGoHello(mod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": greet.ID}, bson.M{"$set": bson.M{
			"tests": ex.Tests, "starterCode": ex.StarterCode, "description": ex.Description,
			"example": ex.Example, "points": ex.Points, "updatedAt": now,
		}})
	}
	var add models.Exercise
	if err := store.Exercises.FindOne(ctx, bson.M{"trackId": trackID, "title": "Сложение"}).Decode(&add); err == nil {
		ex := practiceGoAdd(mod.ID, trackID, now)
		_, _ = store.Exercises.UpdateOne(ctx, bson.M{"_id": add.ID}, bson.M{"$set": bson.M{
			"tests": ex.Tests, "starterCode": ex.StarterCode, "description": ex.Description,
			"example": ex.Example, "points": ex.Points, "updatedAt": now,
		}})
	}
}

func mergeActive(trackID primitive.ObjectID) bson.M {
	return bson.M{"trackId": trackID, "deletedAt": bson.M{"$exists": false}}
}
