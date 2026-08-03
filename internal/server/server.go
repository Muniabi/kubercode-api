package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/config"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/handlers"
	"github.com/Muniabi/kubercode-api/internal/queue"
	"github.com/Muniabi/kubercode-api/internal/runner"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func New(cfg config.Config, store *db.Store) *gin.Engine {
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	authSvc := auth.NewService(cfg)
	authH := &handlers.AuthHandler{Store: store, Auth: authSvc}

	engine := &runner.Engine{
		Local: runner.NewPool(cfg.RunnerWorkers),
	}
	if cfg.Judge0URL != "" {
		engine.Judge0 = runner.NewJudge0Client(cfg.Judge0URL, cfg.Judge0Token)
		log.Printf("judge0 enabled: %s", cfg.Judge0URL)
	} else {
		log.Printf("judge0 disabled (set JUDGE0_URL); using local sandbox for js/go")
	}

	tracksH := &handlers.TracksHandler{Store: store, Engine: engine}
	adminH := &handlers.AdminHandler{Store: store}

	rq, err := queue.Connect(cfg.RedisURL)
	var jobQueue queue.JobQueue
	if err != nil {
		log.Printf("redis unavailable (%v) — using in-memory queue (dev)", err)
		jobQueue = queue.NewMemoryQueue(128)
	} else {
		jobQueue = rq
		log.Printf("redis queue connected: %s", cfg.RedisURL)
	}
	tracksH.Queue = jobQueue
	worker := &queue.Worker{
		Store:    store,
		Queue:    jobQueue,
		Engine:   engine,
		Complete: tracksH,
	}
	worker.Start(context.Background(), cfg.RunnerWorkers)
	log.Printf("run workers started (%d)", cfg.RunnerWorkers)

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"name":    "kubercode-api",
			"version": "0.3.0",
			"docs":    "/health",
		})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "kubercode-api",
			"time":    time.Now().UTC().Format(time.RFC3339),
			"redis":   tracksH.Queue != nil,
			"judge0":  cfg.Judge0URL != "",
			"queue":   cfg.RedisURL,
		})
	})

	v1 := r.Group("/v1")
	{
		v1.POST("/auth/register", authH.Register)
		v1.POST("/auth/login", authH.Login)
		v1.POST("/auth/logout", authH.Logout)
		v1.POST("/auth/refresh", authH.Refresh)

		v1.GET("/tracks", tracksH.ListPublic)
		v1.GET("/tracks/:slug", tracksH.GetBySlug)
		v1.GET("/tracks/:slug/exercises/:exerciseId", tracksH.GetExerciseDetail)

		authed := v1.Group("")
		authed.Use(authSvc.Middleware())
		{
			authed.GET("/me", authH.Me)
			authed.PATCH("/me", authH.UpdateMe)
			authed.GET("/me/progress", tracksH.GetProgress)
			authed.PUT("/me/progress/exercises/:exerciseId", tracksH.UpdateProgress)
			authed.GET("/me/enrollments", tracksH.ListEnrollments)
			authed.POST("/me/enrollments", tracksH.Enroll)
			authed.GET("/me/enrollments/by-track/:trackId", tracksH.GetEnrollmentByTrack)
			authed.GET("/me/stats", tracksH.GetMyStats)
			authed.GET("/me/leaderboard", tracksH.Leaderboard)
			authed.POST("/exercises/:exerciseId/run", tracksH.RunExercise)
			authed.GET("/runs/:jobId", tracksH.GetRun)

			admin := authed.Group("/admin")
			admin.Use(auth.RequireAdmin())
			{
				admin.GET("/stats", adminH.Stats)

				admin.GET("/tracks", adminH.ListTracks)
				admin.POST("/tracks", adminH.CreateTrack)
				admin.GET("/tracks/:id", adminH.GetTrack)
				admin.PATCH("/tracks/:id", adminH.UpdateTrack)
				admin.DELETE("/tracks/:id", adminH.DeleteTrack)
				admin.POST("/tracks/:id/restore", adminH.RestoreTrack)

				admin.GET("/modules", adminH.ListModules)
				admin.POST("/modules", adminH.CreateModule)
				admin.GET("/modules/:id", adminH.GetModule)
				admin.PATCH("/modules/:id", adminH.UpdateModule)
				admin.DELETE("/modules/:id", adminH.DeleteModule)
				admin.POST("/modules/:id/restore", adminH.RestoreModule)

				admin.GET("/exercises", adminH.ListExercises)
				admin.POST("/exercises", adminH.CreateExercise)
				admin.GET("/exercises/:id", adminH.GetExercise)
				admin.PATCH("/exercises/:id", adminH.UpdateExercise)
				admin.DELETE("/exercises/:id", adminH.DeleteExercise)
				admin.POST("/exercises/:id/restore", adminH.RestoreExercise)

				admin.GET("/resources", adminH.ListResources)
				admin.POST("/resources", adminH.CreateResource)
				admin.GET("/resources/:id", adminH.GetResource)
				admin.PATCH("/resources/:id", adminH.UpdateResource)
				admin.DELETE("/resources/:id", adminH.DeleteResource)
				admin.POST("/resources/:id/restore", adminH.RestoreResource)

				admin.GET("/users", adminH.ListUsers)
				admin.GET("/users/:id", adminH.GetUser)
				admin.PATCH("/users/:id", adminH.UpdateUser)
				admin.DELETE("/users/:id", adminH.DeleteUser)
				admin.POST("/users/:id/restore", adminH.RestoreUser)
			}
		}
	}

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Not found",
			"path":  c.Request.URL.Path,
		})
	})

	return r
}
