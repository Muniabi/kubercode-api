package queue

import (
	"context"
	"log"
	"time"

	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/Muniabi/kubercode-api/internal/runner"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Completer interface {
	AwardCompletion(ctx context.Context, userID primitive.ObjectID, ex models.Exercise, code string) error
}

type Worker struct {
	Store    *db.Store
	Queue    JobQueue
	Engine   *runner.Engine
	Complete Completer
}

func (w *Worker) Start(ctx context.Context, workers int) {
	if workers < 1 {
		workers = 2
	}
	for i := 0; i < workers; i++ {
		go w.loop(ctx, i)
	}
}

func (w *Worker) loop(ctx context.Context, id int) {
	log.Printf("run-worker-%d started", id)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		jobID, err := w.Queue.Dequeue(ctx, 2*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("run-worker-%d dequeue: %v", id, err)
			time.Sleep(time.Second)
			continue
		}
		if jobID == "" {
			continue
		}
		if err := w.process(ctx, jobID); err != nil {
			log.Printf("run-worker-%d job %s: %v", id, jobID, err)
		}
	}
}

func (w *Worker) process(ctx context.Context, jobIDHex string) error {
	oid, err := primitive.ObjectIDFromHex(jobIDHex)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, _ = w.Store.RunJobs.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{"status": models.RunJobRunning, "updatedAt": now},
	})

	var job models.RunJob
	if err := w.Store.RunJobs.FindOne(ctx, bson.M{"_id": oid}).Decode(&job); err != nil {
		return err
	}

	var ex models.Exercise
	if err := w.Store.Exercises.FindOne(ctx, bson.M{"_id": job.ExerciseID}).Decode(&ex); err != nil {
		return w.failJob(ctx, oid, "runtime", "Упражнение не найдено.", err.Error())
	}

	tests := make([]runner.TestCase, 0, len(ex.Tests))
	for _, t := range ex.Tests {
		tests = append(tests, runner.TestCase{ID: t.ID, Label: t.Label, Code: t.Code})
	}

	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	start := time.Now()
	res := w.Engine.Execute(runCtx, ex.Language, job.Code, tests)
	if res.DurationMs == 0 {
		res.DurationMs = time.Since(start).Milliseconds()
	}

	status := models.RunJobFailed
	if res.AllPassed {
		status = models.RunJobPassed
	} else if res.RunError != nil && len(res.Tests) == 0 {
		status = models.RunJobErrored
	}

	outTests := make([]models.RunTestResult, 0, len(res.Tests))
	for _, t := range res.Tests {
		outTests = append(outTests, models.RunTestResult{
			ID: t.ID, Label: t.Label, Passed: t.Passed,
			Hint: t.Hint, Technical: t.Technical, Kind: t.Kind, Output: t.Output,
		})
	}
	var runErr *models.RunErrorDetail
	if res.RunError != nil {
		runErr = &models.RunErrorDetail{
			Hint: res.RunError.Hint, Technical: res.RunError.Technical, Kind: res.RunError.Kind,
		}
	}
	completed := time.Now().UTC()
	engine := "local"
	if w.Engine.Judge0 != nil && w.Engine.Judge0.Enabled() {
		engine = "judge0"
	}

	_, err = w.Store.RunJobs.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{
		"$set": bson.M{
			"status":      status,
			"allPassed":   res.AllPassed,
			"tests":       outTests,
			"runError":    runErr,
			"durationMs":  res.DurationMs,
			"engine":      engine,
			"updatedAt":   completed,
			"completedAt": completed,
		},
	})
	if err != nil {
		return err
	}

	if res.AllPassed && w.Complete != nil {
		_ = w.Complete.AwardCompletion(ctx, job.UserID, ex, job.Code)
	} else {
		_, _ = w.Store.Progress.UpdateOne(ctx,
			bson.M{"userId": job.UserID, "exerciseId": job.ExerciseID},
			bson.M{"$set": bson.M{
				"trackId":   job.TrackID,
				"status":    "started",
				"code":      job.Code,
				"updatedAt": completed,
			}},
			options.Update().SetUpsert(true),
		)
	}
	return nil
}

func (w *Worker) failJob(ctx context.Context, id primitive.ObjectID, kind, hint, tech string) error {
	now := time.Now().UTC()
	_, err := w.Store.RunJobs.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{
			"status": models.RunJobErrored,
			"runError": models.RunErrorDetail{Hint: hint, Technical: tech, Kind: kind},
			"updatedAt": now, "completedAt": now,
		},
	})
	return err
}
