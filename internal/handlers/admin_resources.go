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

type resourceBody struct {
	TrackID   string `json:"trackId"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Note      string `json:"note"`
	SortOrder *int   `json:"sortOrder"`
}

func (h *AdminHandler) ListResources(c *gin.Context) {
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
	cur, err := h.Store.Resources.Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)
	items := make([]models.Resource, 0)
	if err := cur.All(ctx, &items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AdminHandler) GetResource(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var r models.Resource
	if err := h.Store.Resources.FindOne(ctx, bson.M{"_id": id}).Decode(&r); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *AdminHandler) CreateResource(c *gin.Context) {
	var body resourceBody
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
	body.URL = strings.TrimSpace(body.URL)
	if body.Title == "" || body.URL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title and url required"})
		return
	}
	sortOrder := 0
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}
	now := time.Now().UTC()
	r := models.Resource{
		TrackID:   trackID,
		Title:     body.Title,
		URL:       body.URL,
		Note:      body.Note,
		SortOrder: sortOrder,
		CreatedAt: now,
		UpdatedAt: now,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Resources.InsertOne(ctx, r)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	r.ID = res.InsertedID.(primitive.ObjectID)
	c.JSON(http.StatusCreated, r)
}

func (h *AdminHandler) UpdateResource(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	var body resourceBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	set := bson.M{"updatedAt": time.Now().UTC()}
	if body.Title != "" {
		set["title"] = strings.TrimSpace(body.Title)
	}
	if body.URL != "" {
		set["url"] = strings.TrimSpace(body.URL)
	}
	set["note"] = body.Note
	if body.SortOrder != nil {
		set["sortOrder"] = *body.SortOrder
	}
	if body.TrackID != "" {
		oid, err := primitive.ObjectIDFromHex(body.TrackID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		set["trackId"] = oid
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Resources.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	var r models.Resource
	_ = h.Store.Resources.FindOne(ctx, bson.M{"_id": id}).Decode(&r)
	c.JSON(http.StatusOK, r)
}

func (h *AdminHandler) DeleteResource(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Resources.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"deletedAt": now, "updatedAt": now},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AdminHandler) RestoreResource(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Resources.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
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
	var r models.Resource
	_ = h.Store.Resources.FindOne(ctx, bson.M{"_id": id}).Decode(&r)
	c.JSON(http.StatusOK, r)
}
