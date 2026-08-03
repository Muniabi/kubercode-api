package handlers

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Leaderboard returns top enrollments by points for a track (or all).
// Auth required. Never exposes emails — only displayName + points.
func (h *TracksHandler) Leaderboard(c *gin.Context) {
	if _, err := auth.UserIDFromContext(c); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	filter := bson.M{}
	if tid := c.Query("trackId"); tid != "" {
		oid, err := primitive.ObjectIDFromHex(tid)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
			return
		}
		filter["trackId"] = oid
	}

	opts := options.Find().SetSort(bson.D{{Key: "points", Value: -1}}).SetLimit(20)
	cur, err := h.Store.Enrollments.Find(ctx, filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)

	var enrollments []models.TrackEnrollment
	if err := cur.All(ctx, &enrollments); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}

	type row struct {
		DisplayName string `json:"displayName"`
		Points      int    `json:"points"`
		TrackSlug   string `json:"trackSlug,omitempty"`
		TrackTitle  string `json:"trackTitle,omitempty"`
	}
	items := make([]row, 0, len(enrollments))
	for _, en := range enrollments {
		var user models.User
		_ = h.Store.Users.FindOne(ctx, bson.M{"_id": en.UserID}).Decode(&user)
		name := user.DisplayName
		if name == "" {
			name = "Студент"
		}
		var track models.Track
		_ = h.Store.Tracks.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{"_id": en.TrackID})).Decode(&track)
		items = append(items, row{
			DisplayName: name,
			Points:      en.Points,
			TrackSlug:   track.Slug,
			TrackTitle:  track.Title,
		})
	}

	sort.SliceStable(items, func(i, j int) bool { return items[i].Points > items[j].Points })
	c.JSON(http.StatusOK, gin.H{"items": items})
}
