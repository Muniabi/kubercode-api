package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/Muniabi/kubercode-api/internal/runner"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type runBody struct {
	Code string `json:"code"`
}

func (h *TracksHandler) RunExercise(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if h.Runner == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "runner unavailable"})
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

	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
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

	tests := make([]runner.TestCase, 0, len(ex.Tests))
	for _, t := range ex.Tests {
		tests = append(tests, runner.TestCase{ID: t.ID, Label: t.Label, Code: t.Code})
	}

	res := h.Runner.Submit(ctx, ex.Language, body.Code, tests)

	status := "failed"
	if res.AllPassed {
		status = "passed"
	}
	if res.RunError != nil && len(res.Tests) == 0 {
		status = "error"
	}

	testsOut := make([]gin.H, 0, len(res.Tests))
	for _, t := range res.Tests {
		item := gin.H{
			"id":     t.ID,
			"label":  t.Label,
			"passed": t.Passed,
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
	if res.RunError != nil {
		runErr = gin.H{
			"hint": res.RunError.Hint,
			"technical": gin.H{
				"message": res.RunError.Technical,
				"kind":    res.RunError.Kind,
			},
		}
	}

	progressStatus := "started"
	if res.AllPassed {
		progressStatus = "completed"
		_ = h.awardCompletion(ctx, userID, ex, body.Code)
	} else {
		_, _ = h.Store.Progress.UpdateOne(ctx,
			bson.M{"userId": userID, "exerciseId": ex.ID},
			bson.M{"$set": bson.M{
				"trackId":   ex.TrackID,
				"status":    "started",
				"code":      body.Code,
				"updatedAt": time.Now().UTC(),
			}},
			options.Update().SetUpsert(true),
		)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     status,
		"allPassed":  res.AllPassed,
		"durationMs": res.DurationMs,
		"tests":      testsOut,
		"runError":   runErr,
		"progress":   progressStatus,
	})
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
