package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type enrollBody struct {
	TrackID string `json:"trackId"`
}

func (h *TracksHandler) ListEnrollments(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	cur, err := h.Store.Enrollments.Find(ctx, bson.M{"userId": userID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}))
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
	if enrollments == nil {
		enrollments = []models.TrackEnrollment{}
	}

	items := make([]gin.H, 0, len(enrollments))
	for _, en := range enrollments {
		var track models.Track
		if err := h.Store.Tracks.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{
			"_id": en.TrackID,
		})).Decode(&track); err != nil {
			continue
		}

		continueExerciseID, firstExerciseID, pct := h.trackLearningPointers(ctx, userID, track.ID)

		items = append(items, gin.H{
			"id":                 en.ID.Hex(),
			"trackId":            track.ID.Hex(),
			"status":             en.Status,
			"createdAt":          en.CreatedAt,
			"updatedAt":          en.UpdatedAt,
			"track":              track,
			"progressPercent":    pct,
			"points":             en.Points,
			"firstExerciseId":    firstExerciseID,
			"continueExerciseId": continueExerciseID,
		})
	}

	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *TracksHandler) GetMyStats(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	cur, err := h.Store.Enrollments.Find(ctx, bson.M{"userId": userID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)
	var enrollments []models.TrackEnrollment
	_ = cur.All(ctx, &enrollments)

	totalPoints := 0
	tracksCompleted := 0
	for _, en := range enrollments {
		totalPoints += en.Points
		_, _, pct := h.trackLearningPointers(ctx, userID, en.TrackID)
		if pct >= 100 {
			tracksCompleted++
		}
	}

	progCur, err := h.Store.Progress.Find(ctx, bson.M{
		"userId": userID,
		"status": "completed",
	})
	streakDays := 0
	if err == nil {
		var items []models.UserExerciseProgress
		_ = progCur.All(ctx, &items)
		_ = progCur.Close(ctx)
		streakDays = computeStreakDays(items)
	}

	c.JSON(http.StatusOK, gin.H{
		"streakDays":      streakDays,
		"totalPoints":     totalPoints,
		"tracksCompleted": tracksCompleted,
		"tracksTotal":     len(enrollments),
	})
}

func computeStreakDays(items []models.UserExerciseProgress) int {
	if len(items) == 0 {
		return 0
	}
	days := map[string]struct{}{}
	for _, p := range items {
		days[p.UpdatedAt.UTC().Format("2006-01-02")] = struct{}{}
	}
	streak := 0
	day := time.Now().UTC().Truncate(24 * time.Hour)
	for {
		key := day.Format("2006-01-02")
		if _, ok := days[key]; !ok {
			// allow starting from yesterday if nothing today
			if streak == 0 && day.Equal(time.Now().UTC().Truncate(24*time.Hour)) {
				day = day.Add(-24 * time.Hour)
				continue
			}
			break
		}
		streak++
		day = day.Add(-24 * time.Hour)
	}
	return streak
}

func (h *TracksHandler) Enroll(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var body enrollBody
	if err := c.ShouldBindJSON(&body); err != nil || body.TrackID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "trackId required"})
		return
	}
	trackID, err := primitive.ObjectIDFromHex(body.TrackID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var track models.Track
	if err := h.Store.Tracks.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{
		"_id":       trackID,
		"published": true,
	})).Decode(&track); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "track not found"})
		return
	}

	now := time.Now().UTC()
	var existing models.TrackEnrollment
	err = h.Store.Enrollments.FindOne(ctx, bson.M{"userId": userID, "trackId": trackID}).Decode(&existing)
	if err == nil {
		c.JSON(http.StatusOK, gin.H{
			"ok":      true,
			"already": true,
			"enrollment": gin.H{
				"id":        existing.ID.Hex(),
				"trackId":   track.ID.Hex(),
				"status":    existing.Status,
				"createdAt": existing.CreatedAt,
				"updatedAt": existing.UpdatedAt,
			},
		})
		return
	}
	if err != mongo.ErrNoDocuments {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}

	en := models.TrackEnrollment{
		UserID:    userID,
		TrackID:   trackID,
		Status:    "active",
		CreatedAt: now,
		UpdatedAt: now,
	}
	res, err := h.Store.Enrollments.InsertOne(ctx, en)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	en.ID = res.InsertedID.(primitive.ObjectID)

	c.JSON(http.StatusCreated, gin.H{
		"ok":      true,
		"already": false,
		"enrollment": gin.H{
			"id":        en.ID.Hex(),
			"trackId":   track.ID.Hex(),
			"status":    en.Status,
			"createdAt": en.CreatedAt,
			"updatedAt": en.UpdatedAt,
		},
	})
}

func (h *TracksHandler) GetEnrollmentByTrack(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	trackID, err := primitive.ObjectIDFromHex(c.Param("trackId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trackId"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var en models.TrackEnrollment
	err = h.Store.Enrollments.FindOne(ctx, bson.M{"userId": userID, "trackId": trackID}).Decode(&en)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"enrolled": false})
		return
	}

	continueExerciseID, firstExerciseID, pct := h.trackLearningPointers(ctx, userID, trackID)
	c.JSON(http.StatusOK, gin.H{
		"enrolled":           true,
		"status":             en.Status,
		"progressPercent":    pct,
		"firstExerciseId":    firstExerciseID,
		"continueExerciseId": continueExerciseID,
	})
}

func (h *TracksHandler) trackLearningPointers(
	ctx context.Context,
	userID, trackID primitive.ObjectID,
) (continueID, firstID *string, pct int) {
	exCur, err := h.Store.Exercises.Find(ctx,
		mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": trackID}),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}),
	)
	if err != nil {
		return nil, nil, 0
	}
	var exercises []models.Exercise
	_ = exCur.All(ctx, &exercises)
	_ = exCur.Close(ctx)
	if len(exercises) == 0 {
		return nil, nil, 0
	}

	first := exercises[0].ID.Hex()
	firstID = &first

	progCur, err := h.Store.Progress.Find(ctx, bson.M{"userId": userID, "trackId": trackID})
	progressByEx := map[string]string{}
	if err == nil {
		var items []models.UserExerciseProgress
		_ = progCur.All(ctx, &items)
		_ = progCur.Close(ctx)
		for _, p := range items {
			progressByEx[p.ExerciseID.Hex()] = p.Status
		}
	}

	completed := 0
	var continueCandidate *string
	for _, ex := range exercises {
		id := ex.ID.Hex()
		st := progressByEx[id]
		if st == "completed" {
			completed++
			continue
		}
		if continueCandidate == nil {
			continueCandidate = &id
		}
	}
	if continueCandidate == nil {
		// all done — point to last
		last := exercises[len(exercises)-1].ID.Hex()
		continueCandidate = &last
	}
	pct = (completed * 100) / len(exercises)
	return continueCandidate, firstID, pct
}
