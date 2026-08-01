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
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type trackBody struct {
	Slug         string            `json:"slug"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Icon         string            `json:"icon"`
	Color        string            `json:"color"`
	Border       string            `json:"border"`
	Difficulty   models.Difficulty `json:"difficulty"`
	Tags         []string          `json:"tags"`
	HoursLabel   string            `json:"hoursLabel"`
	SortOrder    *int              `json:"sortOrder"`
	Published    *bool             `json:"published"`
	Tagline      string            `json:"tagline"`
	Overview     string            `json:"overview"`
	UsedFor      string            `json:"usedFor"`
	CompanyStory string            `json:"companyStory"`
	Motivation   string            `json:"motivation"`
}

func (h *AdminHandler) ListTracks(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	cur, err := h.Store.Tracks.Find(ctx, listFilter(c),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}, {Key: "title", Value: 1}}))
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
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AdminHandler) GetTrack(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var track models.Track
	if err := h.Store.Tracks.FindOne(ctx, bson.M{"_id": id}).Decode(&track); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, track)
}

func (h *AdminHandler) CreateTrack(c *gin.Context) {
	var body trackBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	body.Slug = strings.TrimSpace(strings.ToLower(body.Slug))
	body.Title = strings.TrimSpace(body.Title)
	if body.Slug == "" || body.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug and title required"})
		return
	}
	if body.Difficulty == "" {
		body.Difficulty = models.DifficultyBeginner
	}
	if body.Tags == nil {
		body.Tags = []string{}
	}
	sortOrder := 0
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}
	published := false
	if body.Published != nil {
		published = *body.Published
	}
	now := time.Now().UTC()
	track := models.Track{
		Slug:         body.Slug,
		Title:        body.Title,
		Description:  body.Description,
		Icon:         body.Icon,
		Color:        body.Color,
		Border:       body.Border,
		Difficulty:   body.Difficulty,
		Tags:         body.Tags,
		HoursLabel:   body.HoursLabel,
		SortOrder:    sortOrder,
		Published:    published,
		Tagline:      body.Tagline,
		Overview:     body.Overview,
		UsedFor:      body.UsedFor,
		CompanyStory: body.CompanyStory,
		Motivation:   body.Motivation,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Tracks.InsertOne(ctx, track)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "slug already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	track.ID = res.InsertedID.(primitive.ObjectID)
	c.JSON(http.StatusCreated, track)
}

func (h *AdminHandler) UpdateTrack(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	var body trackBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	set := bson.M{"updatedAt": time.Now().UTC()}
	if body.Slug != "" {
		set["slug"] = strings.TrimSpace(strings.ToLower(body.Slug))
	}
	if body.Title != "" {
		set["title"] = strings.TrimSpace(body.Title)
	}
	set["description"] = body.Description
	set["icon"] = body.Icon
	set["color"] = body.Color
	set["border"] = body.Border
	if body.Difficulty != "" {
		set["difficulty"] = body.Difficulty
	}
	if body.Tags != nil {
		set["tags"] = body.Tags
	}
	set["hoursLabel"] = body.HoursLabel
	if body.SortOrder != nil {
		set["sortOrder"] = *body.SortOrder
	}
	if body.Published != nil {
		set["published"] = *body.Published
	}
	set["tagline"] = body.Tagline
	set["overview"] = body.Overview
	set["usedFor"] = body.UsedFor
	set["companyStory"] = body.CompanyStory
	set["motivation"] = body.Motivation

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Tracks.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "slug already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	var track models.Track
	_ = h.Store.Tracks.FindOne(ctx, bson.M{"_id": id}).Decode(&track)
	c.JSON(http.StatusOK, track)
}

func (h *AdminHandler) DeleteTrack(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Tracks.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"deletedAt": now, "updatedAt": now, "published": false},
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

func (h *AdminHandler) RestoreTrack(c *gin.Context) {
	id, ok := parseObjectID(c, "id")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	res, err := h.Store.Tracks.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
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
	var track models.Track
	_ = h.Store.Tracks.FindOne(ctx, bson.M{"_id": id}).Decode(&track)
	c.JSON(http.StatusOK, track)
}
