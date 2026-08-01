package server

import (
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/config"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/handlers"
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

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"name":    "kubercode-api",
			"version": "0.2.0",
			"docs":    "/health",
		})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "kubercode-api",
			"time":    time.Now().UTC().Format(time.RFC3339),
		})
	})

	v1 := r.Group("/v1")
	{
		v1.POST("/auth/register", authH.Register)
		v1.POST("/auth/login", authH.Login)
		v1.POST("/auth/logout", authH.Logout)
		v1.POST("/auth/refresh", authH.Refresh)

		authed := v1.Group("")
		authed.Use(authSvc.Middleware())
		{
			authed.GET("/me", authH.Me)
		}

		v1.GET("/tracks", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"items":   []any{},
				"message": "Tracks stub — empty list",
			})
		})
	}

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Not found",
			"path":  c.Request.URL.Path,
		})
	})

	return r
}
