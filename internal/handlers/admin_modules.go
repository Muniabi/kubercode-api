package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type moduleBody struct {
	TrackID     string `json:"trackId"`
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	SortOrder   *int   `json:"sortOrder"`
}

func (h *AdminHandler) ListModules(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	filter := listFilter(c)
	if tid := c.Query("trackId"); tid != "" {
		oid, err := primitive.ObjectIDFromHex(tid)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		filter = mergeFilter(filter, bson.M{"trackId": oid})
	}
	cur, err := h.Store.Modules.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)
	items := make([]models.Module, 0)
	if err := cur.All(ctx, &items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AdminHandler) GetModule(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var m models.Module
	if err := h.Store.Modules.FindOne(ctx, bson.M{"_id": id}).Decode(&m); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, m)
}

func (h *AdminHandler) CreateModule(c *gin.Context) {
	var body moduleBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	trackID, err := primitive.ObjectIDFromHex(body.TrackID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	body.Key = strings.TrimSpace(body.Key)
	if body.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title required"})
		return
	}
	sortOrder := 0
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}
	now := time.Now().UTC()
	m := models.Module{
		TrackID:     trackID,
		Key:         body.Key,
		Title:       body.Title,
		Description: body.Description,
		SortOrder:   sortOrder,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Modules.InsertOne(ctx, m)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	m.ID = res.InsertedID.(primitive.ObjectID)
	h.recountTrack(ctx, trackID)
	c.JSON(http.StatusCreated, m)
}

func (h *AdminHandler) UpdateModule(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	var body moduleBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	set := bson.M{"updatedAt": time.Now().UTC()}
	if body.Title != "" {
		set["title"] = strings.TrimSpace(body.Title)
	}
	set["key"] = strings.TrimSpace(body.Key)
	set["description"] = body.Description
	if body.SortOrder != nil {
		set["sortOrder"] = *body.SortOrder
	}
	var trackID primitive.ObjectID
	if body.TrackID != "" {
		oid, err := primitive.ObjectIDFromHex(body.TrackID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		set["trackId"] = oid
		trackID = oid
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var existing models.Module
	if err := h.Store.Modules.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if _, err := h.Store.Modules.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	h.recountTrack(ctx, existing.TrackID)
	if trackID != primitive.NilObjectID && trackID != existing.TrackID {
		h.recountTrack(ctx, trackID)
	}
	_ = h.Store.Modules.FindOne(ctx, bson.M{"_id": id}).Decode(&existing)
	c.JSON(http.StatusOK, existing)
}

func (h *AdminHandler) DeleteModule(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var existing models.Module
	if err := h.Store.Modules.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	_, err := h.Store.Modules.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"deletedAt": now, "updatedAt": now},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	h.recountTrack(ctx, existing.TrackID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AdminHandler) RestoreModule(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Modules.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set":   bson.M{"updatedAt": time.Now().UTC()},
		"$unset": bson.M{"deletedAt": ""},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	var m models.Module
	_ = h.Store.Modules.FindOne(ctx, bson.M{"_id": id}).Decode(&m)
	h.recountTrack(ctx, m.TrackID)
	c.JSON(http.StatusOK, m)
}
