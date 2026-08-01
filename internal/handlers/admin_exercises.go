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

type exerciseBody struct {
	ModuleID  string              `json:"moduleId"`
	TrackID   string              `json:"trackId"`
	Title     string              `json:"title"`
	Type      models.ExerciseType `json:"type"`
	SortOrder *int                `json:"sortOrder"`
}

func (h *AdminHandler) ListExercises(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	filter := listFilter(c)
	if mid := c.Query("moduleId"); mid != "" {
		oid, err := primitive.ObjectIDFromHex(mid)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid moduleId"})
			return
		}
		filter = mergeFilter(filter, bson.M{"moduleId": oid})
	}
	if tid := c.Query("trackId"); tid != "" {
		oid, err := primitive.ObjectIDFromHex(tid)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		filter = mergeFilter(filter, bson.M{"trackId": oid})
	}
	cur, err := h.Store.Exercises.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)
	items := make([]models.Exercise, 0)
	if err := cur.All(ctx, &items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AdminHandler) GetExercise(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var ex models.Exercise
	if err := h.Store.Exercises.FindOne(ctx, bson.M{"_id": id}).Decode(&ex); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, ex)
}

func (h *AdminHandler) CreateExercise(c *gin.Context) {
	var body exerciseBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	moduleID, err := primitive.ObjectIDFromHex(body.ModuleID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid moduleId"})
		return
	}
	trackID, err := primitive.ObjectIDFromHex(body.TrackID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	if body.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title required"})
		return
	}
	if body.Type == "" {
		body.Type = models.ExercisePractice
	}
	sortOrder := 0
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}
	now := time.Now().UTC()
	ex := models.Exercise{
		ModuleID:  moduleID,
		TrackID:   trackID,
		Title:     body.Title,
		Type:      body.Type,
		SortOrder: sortOrder,
		CreatedAt: now,
		UpdatedAt: now,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Exercises.InsertOne(ctx, ex)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	ex.ID = res.InsertedID.(primitive.ObjectID)
	h.recountTrack(ctx, trackID)
	c.JSON(http.StatusCreated, ex)
}

func (h *AdminHandler) UpdateExercise(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	var body exerciseBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	set := bson.M{"updatedAt": time.Now().UTC()}
	if body.Title != "" {
		set["title"] = strings.TrimSpace(body.Title)
	}
	if body.Type != "" {
		set["type"] = body.Type
	}
	if body.SortOrder != nil {
		set["sortOrder"] = *body.SortOrder
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var existing models.Exercise
	if err := h.Store.Exercises.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if body.ModuleID != "" {
		oid, err := primitive.ObjectIDFromHex(body.ModuleID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid moduleId"})
			return
		}
		set["moduleId"] = oid
	}
	trackID := existing.TrackID
	if body.TrackID != "" {
		oid, err := primitive.ObjectIDFromHex(body.TrackID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		set["trackId"] = oid
		trackID = oid
	}
	if _, err := h.Store.Exercises.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	h.recountTrack(ctx, existing.TrackID)
	if trackID != existing.TrackID {
		h.recountTrack(ctx, trackID)
	}
	_ = h.Store.Exercises.FindOne(ctx, bson.M{"_id": id}).Decode(&existing)
	c.JSON(http.StatusOK, existing)
}

func (h *AdminHandler) DeleteExercise(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var existing models.Exercise
	if err := h.Store.Exercises.FindOne(ctx, bson.M{"_id": id}).Decode(&existing); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	_, err := h.Store.Exercises.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"deletedAt": now, "updatedAt": now},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	h.recountTrack(ctx, existing.TrackID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AdminHandler) RestoreExercise(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Exercises.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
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
	var ex models.Exercise
	_ = h.Store.Exercises.FindOne(ctx, bson.M{"_id": id}).Decode(&ex)
	h.recountTrack(ctx, ex.TrackID)
	c.JSON(http.StatusOK, ex)
}
