package handlers

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/Muniabi/kubercode-api/internal/queue"
	"github.com/Muniabi/kubercode-api/internal/runner"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type TracksHandler struct {
	Store  *db.Store
	Engine *runner.Engine
	Queue  queue.JobQueue

	rateMu sync.Mutex
	rate   map[string][]time.Time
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

func (h *TracksHandler) GetExerciseDetail(c *gin.Context) {
	slug := c.Param("slug")
	exerciseIdStr := c.Param("exerciseId")

	if slug == "" || exerciseIdStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug and exerciseId required"})
		return
	}

	exID, err := primitive.ObjectIDFromHex(exerciseIdStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exerciseId"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var track models.Track
	err = h.Store.Tracks.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{
		"slug":      slug,
		"published": true,
	})).Decode(&track)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "track not found"})
		return
	}

	var targetEx models.Exercise
	err = h.Store.Exercises.FindOne(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{
		"_id":     exID,
		"trackId": track.ID,
	})).Decode(&targetEx)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exercise not found"})
		return
	}

	var module models.Module
	_ = h.Store.Modules.FindOne(ctx, bson.M{"_id": targetEx.ModuleID}).Decode(&module)

	exCur, err := h.Store.Exercises.Find(ctx,
		mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": track.ID}),
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}}),
	)
	var allTrackExs []models.Exercise
	if err == nil {
		_ = exCur.All(ctx, &allTrackExs)
		_ = exCur.Close(ctx)
	}

	moduleExercises := make([]models.Exercise, 0)
	for _, ex := range allTrackExs {
		if ex.ModuleID == targetEx.ModuleID {
			moduleExercises = append(moduleExercises, ex)
		}
	}

	moduleIndex := 1
	for i, ex := range moduleExercises {
		if ex.ID == targetEx.ID {
			moduleIndex = i + 1
			break
		}
	}

	var prevID, nextID *string
	for i, ex := range allTrackExs {
		if ex.ID == targetEx.ID {
			if i > 0 {
				str := allTrackExs[i-1].ID.Hex()
				prevID = &str
			}
			if i < len(allTrackExs)-1 {
				str := allTrackExs[i+1].ID.Hex()
				nextID = &str
			}
			break
		}
	}

	key := module.Key
	if key == "" {
		key = module.ID.Hex()
	}

	moduleIDs := make([]string, 0, len(moduleExercises))
	for _, ex := range moduleExercises {
		moduleIDs = append(moduleIDs, ex.ID.Hex())
	}

	publicTests := make([]gin.H, 0, len(targetEx.Tests))
	for _, t := range targetEx.Tests {
		publicTests = append(publicTests, gin.H{
			"id":    t.ID,
			"label": t.Label,
		})
	}

	points := targetEx.Points
	if points <= 0 {
		if targetEx.Type == models.ExerciseTutorial {
			points = 5
		} else {
			points = 10
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"exercise": gin.H{
			"id":               targetEx.ID.Hex(),
			"title":            targetEx.Title,
			"type":             targetEx.Type,
			"description":      targetEx.Description,
			"article":          targetEx.Article,
			"example":          targetEx.Example,
			"videoUrl":         targetEx.VideoURL,
			"materials":        targetEx.Materials,
			"language":         targetEx.Language,
			"starterCode":      targetEx.StarterCode,
			"solutionFileName": targetEx.SolutionFileName,
			"tests":            publicTests,
			"hints":            targetEx.Hints,
			"points":           points,
		},
		"track": gin.H{
			"id":    track.ID.Hex(),
			"slug":  track.Slug,
			"title": track.Title,
		},
		"module": gin.H{
			"id":    module.ID.Hex(),
			"key":   key,
			"title": module.Title,
		},
		"context": gin.H{
			"index":         moduleIndex,
			"totalInModule": len(moduleExercises),
			"prevId":        prevID,
			"nextId":        nextID,
			"exerciseIds":   moduleIDs,
		},
	})
}

func (h *TracksHandler) GetProgress(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	filter := bson.M{"userId": userID}
	if tid := c.Query("trackId"); tid != "" {
		if oid, err := primitive.ObjectIDFromHex(tid); err == nil {
			filter["trackId"] = oid
		}
	}
	cur, err := h.Store.Progress.Find(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer cur.Close(ctx)

	var items []models.UserExerciseProgress
	if err := cur.All(ctx, &items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}

	progressMap := make(map[string]gin.H)
	for _, p := range items {
		progressMap[p.ExerciseID.Hex()] = gin.H{
			"status":    p.Status,
			"code":      p.Code,
			"updatedAt": p.UpdatedAt,
		}
	}
	c.JSON(http.StatusOK, gin.H{"progress": progressMap})
}

type updateProgressBody struct {
	TrackID string `json:"trackId"`
	Status  string `json:"status"`
	Code    string `json:"code"`
}

func (h *TracksHandler) UpdateProgress(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	exIDStr := c.Param("exerciseId")
	exID, err := primitive.ObjectIDFromHex(exIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid exerciseId"})
		return
	}

	var body updateProgressBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if body.Status == "" {
		body.Status = "started"
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	now := time.Now().UTC()
	set := bson.M{
		"updatedAt": now,
	}
	if body.Code != "" {
		set["code"] = body.Code
	}
	if body.TrackID != "" {
		if tid, err := primitive.ObjectIDFromHex(body.TrackID); err == nil {
			set["trackId"] = tid
		}
	}

	// Never downgrade completed → started
	var existing models.UserExerciseProgress
	err = h.Store.Progress.FindOne(ctx, bson.M{"userId": userID, "exerciseId": exID}).Decode(&existing)
	if err == nil && existing.Status == "completed" && body.Status == "started" {
		set["status"] = "completed"
	} else {
		set["status"] = body.Status
	}

	opts := options.Update().SetUpsert(true)
	_, err = h.Store.Progress.UpdateOne(
		ctx,
		bson.M{"userId": userID, "exerciseId": exID},
		bson.M{"$set": set},
		opts,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}

	if set["status"] == "completed" {
		var ex models.Exercise
		if err := h.Store.Exercises.FindOne(ctx, bson.M{"_id": exID}).Decode(&ex); err == nil {
			_ = h.awardCompletion(ctx, userID, ex, body.Code)
		}
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "status": set["status"]})
}
