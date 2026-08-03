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
	"go.mongodb.org/mongo-driver/mongo/options"
)

type runBody struct {
	Code string `json:"code"`
}

// RunExercise enqueues an async judge job. Requires Bearer token.
// Returns 202 { jobId, status: "queued" }.
func (h *TracksHandler) RunExercise(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if h.Queue == nil || h.Engine == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "runner queue unavailable"})
		return
	}

	exID, err := primitive.ObjectIDFromHex(c.Param("exerciseId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exerciseId"})
		return
	}

	var body runBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if len(body.Code) > 100_000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code too large"})
		return
	}
	if !h.allowRun(userID.Hex()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit: too many runs"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var ex models.Exercise
	if err := h.Store.Exercises.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{"_id": exID})).Decode(&ex); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exercise not found"})
		return
	}
	if ex.Type != models.ExercisePractice {
		c.JSON(http.StatusBadRequest, gin.H{"error": "only practice exercises can be run"})
		return
	}

	now := time.Now().UTC()
	job := models.RunJob{
		UserID:     userID,
		ExerciseID: ex.ID,
		TrackID:    ex.TrackID,
		Language:   ex.Language,
		Code:       body.Code,
		Status:     models.RunJobQueued,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	res, err := h.Store.RunJobs.InsertOne(ctx, job)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	jobID := res.InsertedID.(primitive.ObjectID)

	if err := h.Queue.Enqueue(ctx, jobID.Hex()); err != nil {
		_, _ = h.Store.RunJobs.UpdateOne(ctx, bson.M{"_id": jobID}, bson.M{
			"$set": bson.M{
				"status": models.RunJobErrored,
				"runError": models.RunErrorDetail{
					Hint: "Не удалось поставить задачу в очередь.", Technical: err.Error(), Kind: "queue",
				},
				"updatedAt": time.Now().UTC(),
			},
		})
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "queue unavailable"})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"jobId":  jobID.Hex(),
		"status": models.RunJobQueued,
	})
}

// GetRun returns run job for the authenticated owner only.
func (h *TracksHandler) GetRun(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	jobID, err := primitive.ObjectIDFromHex(c.Param("jobId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid jobId"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var job models.RunJob
	if err := h.Store.RunJobs.FindOne(ctx, bson.M{"_id": jobID}).Decode(&job); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if job.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	testsOut := make([]gin.H, 0, len(job.Tests))
	for _, t := range job.Tests {
		item := gin.H{"id": t.ID, "label": t.Label, "passed": t.Passed}
		if t.Output != "" {
			item["output"] = t.Output
		}
		if !t.Passed {
			if t.Hint != "" {
				item["hint"] = t.Hint
			}
			if t.Technical != "" {
				item["technical"] = gin.H{"message": t.Technical, "kind": t.Kind}
			}
		}
		testsOut = append(testsOut, item)
	}
	var runErr any
	if job.RunError != nil {
		runErr = gin.H{
			"hint": job.RunError.Hint,
			"technical": gin.H{
				"message": job.RunError.Technical,
				"kind":    job.RunError.Kind,
			},
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"jobId":      job.ID.Hex(),
		"status":     job.Status,
		"allPassed":  job.AllPassed,
		"durationMs": job.DurationMs,
		"tests":      testsOut,
		"runError":   runErr,
		"engine":     job.Engine,
		"createdAt":  job.CreatedAt,
		"updatedAt":  job.UpdatedAt,
	})
}

func (h *TracksHandler) AwardCompletion(ctx context.Context, userID primitive.ObjectID, ex models.Exercise, code string) error {
	return h.awardCompletion(ctx, userID, ex, code)
}

func (h *TracksHandler) awardCompletion(ctx context.Context, userID primitive.ObjectID, ex models.Exercise, code string) error {
	now := time.Now().UTC()
	points := ex.Points
	if points <= 0 {
		if ex.Type == models.ExerciseTutorial {
			points = 5
		} else {
			points = 10
		}
	}

	var existing models.UserExerciseProgress
	err := h.Store.Progress.FindOne(ctx, bson.M{"userId": userID, "exerciseId": ex.ID}).Decode(&existing)
	alreadyAwarded := err == nil && existing.PointsAwarded > 0

	set := bson.M{
		"trackId":   ex.TrackID,
		"status":    "completed",
		"code":      code,
		"updatedAt": now,
	}
	if !alreadyAwarded {
		set["pointsAwarded"] = points
	}

	_, err = h.Store.Progress.UpdateOne(ctx,
		bson.M{"userId": userID, "exerciseId": ex.ID},
		bson.M{"$set": set},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		return err
	}

	if !alreadyAwarded {
		_, _ = h.Store.Enrollments.UpdateOne(ctx,
			bson.M{"userId": userID, "trackId": ex.TrackID},
			bson.M{"$inc": bson.M{"points": points}, "$set": bson.M{"updatedAt": now}},
		)
	}
	return nil
}

func (h *TracksHandler) allowRun(userKey string) bool {
	h.rateMu.Lock()
	defer h.rateMu.Unlock()
	if h.rate == nil {
		h.rate = map[string][]time.Time{}
	}
	now := time.Now()
	cut := now.Add(-time.Minute)
	kept := make([]time.Time, 0, 8)
	for _, t := range h.rate[userKey] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 20 {
		h.rate[userKey] = kept
		return false
	}
	h.rate[userKey] = append(kept, now)
	return true
}
