package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type TracksHandler struct {
	Store *db.Store
}

type moduleWithExercises struct {
	ID          string              `json:"id"`
	Key         string              `json:"key"`
	Title       string              `json:"title"`
	Description string              `json:"description"`
	SortOrder   int                 `json:"sortOrder"`
	Exercises   []exercisePublicDTO `json:"exercises"`
}

type exercisePublicDTO struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	SortOrder int    `json:"sortOrder"`
}

func (h *TracksHandler) ListPublic(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	filter := mergeFilter(db.NotDeletedFilter(), bson.M{"published": true})
	opts := options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}, {Key: "title", Value: 1}})
	cur, err := h.Store.Tracks.Find(ctx, filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)

	items := make([]models.Track, 0)
	if err := cur.All(ctx, &items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if items == nil {
		items = []models.Track{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *TracksHandler) GetBySlug(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	var track models.Track
	err := h.Store.Tracks.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{
		"slug":      slug,
		"published": true,
	})).Decode(&track)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "track not found"})
		return
	}

	modCur, err := h.Store.Modules.Find(ctx,
		mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": track.ID}),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	var modules []models.Module
	if err := modCur.All(ctx, &modules); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	_ = modCur.Close(ctx)

	exCur, err := h.Store.Exercises.Find(ctx,
		mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": track.ID}),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	var exercises []models.Exercise
	if err := exCur.All(ctx, &exercises); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	_ = exCur.Close(ctx)

	byModule := map[string][]exercisePublicDTO{}
	for _, ex := range exercises {
		mid := ex.ModuleID.Hex()
		byModule[mid] = append(byModule[mid], exercisePublicDTO{
			ID:        ex.ID.Hex(),
			Title:     ex.Title,
			Type:      string(ex.Type),
			SortOrder: ex.SortOrder,
		})
	}

	outMods := make([]moduleWithExercises, 0, len(modules))
	for _, m := range modules {
		exs := byModule[m.ID.Hex()]
		if exs == nil {
			exs = []exercisePublicDTO{}
		}
		key := m.Key
		if key == "" {
			key = m.ID.Hex()
		}
		outMods = append(outMods, moduleWithExercises{
			ID:          m.ID.Hex(),
			Key:         key,
			Title:       m.Title,
			Description: m.Description,
			SortOrder:   m.SortOrder,
			Exercises:   exs,
		})
	}

	resCur, err := h.Store.Resources.Find(ctx,
		mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": track.ID}),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	resources := make([]models.Resource, 0)
	if err := resCur.All(ctx, &resources); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	_ = resCur.Close(ctx)

	c.JSON(http.StatusOK, gin.H{
		"track":     track,
		"modules":   outMods,
		"resources": resources,
	})
}
