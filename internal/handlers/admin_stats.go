package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
)

type AdminHandler struct {
	Store *db.Store
}

func (h *AdminHandler) Stats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	active := db.NotDeletedFilter()
	deleted := db.DeletedOnlyFilter()

	count := func(coll *mongo.Collection, filter interface{}) int64 {
		n, _ := coll.CountDocuments(ctx, filter)
		return n
	}

	c.JSON(http.StatusOK, gin.H{
		"tracks":           count(h.Store.Tracks, active),
		"modules":          count(h.Store.Modules, active),
		"exercises":        count(h.Store.Exercises, active),
		"resources":        count(h.Store.Resources, active),
		"users":            count(h.Store.Users, active),
		"deletedTracks":    count(h.Store.Tracks, deleted),
		"deletedModules":   count(h.Store.Modules, deleted),
		"deletedExercises": count(h.Store.Exercises, deleted),
		"deletedResources": count(h.Store.Resources, deleted),
		"deletedUsers":     count(h.Store.Users, deleted),
	})
}
