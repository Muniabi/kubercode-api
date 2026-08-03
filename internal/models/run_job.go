package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type RunJobStatus string

const (
	RunJobQueued  RunJobStatus = "queued"
	RunJobRunning RunJobStatus = "running"
	RunJobPassed  RunJobStatus = "passed"
	RunJobFailed  RunJobStatus = "failed"
	RunJobErrored RunJobStatus = "error"
)

type RunTestResult struct {
	ID        string `bson:"id" json:"id"`
	Label     string `bson:"label" json:"label"`
	Passed    bool   `bson:"passed" json:"passed"`
	Hint      string `bson:"hint,omitempty" json:"hint,omitempty"`
	Technical string `bson:"technical,omitempty" json:"technical,omitempty"`
	Kind      string `bson:"kind,omitempty" json:"kind,omitempty"`
	Output    string `bson:"output,omitempty" json:"output,omitempty"`
}

type RunErrorDetail struct {
	Hint      string `bson:"hint" json:"hint"`
	Technical string `bson:"technical,omitempty" json:"technical,omitempty"`
	Kind      string `bson:"kind,omitempty" json:"kind,omitempty"`
}

type RunJob struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID      primitive.ObjectID `bson:"userId" json:"userId"`
	ExerciseID  primitive.ObjectID `bson:"exerciseId" json:"exerciseId"`
	TrackID     primitive.ObjectID `bson:"trackId" json:"trackId"`
	Language    string             `bson:"language" json:"language"`
	Code        string             `bson:"code" json:"-"`
	Status      RunJobStatus       `bson:"status" json:"status"`
	AllPassed   bool               `bson:"allPassed" json:"allPassed"`
	Tests       []RunTestResult    `bson:"tests,omitempty" json:"tests,omitempty"`
	RunError    *RunErrorDetail    `bson:"runError,omitempty" json:"runError,omitempty"`
	DurationMs  int64              `bson:"durationMs,omitempty" json:"durationMs,omitempty"`
	Engine      string             `bson:"engine,omitempty" json:"engine,omitempty"`
	CreatedAt   time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time          `bson:"updatedAt" json:"updatedAt"`
	CompletedAt *time.Time         `bson:"completedAt,omitempty" json:"completedAt,omitempty"`
}
